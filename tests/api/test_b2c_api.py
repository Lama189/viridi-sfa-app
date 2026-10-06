from decimal import Decimal
from unittest.mock import AsyncMock
from uuid import uuid4

import pytest
import pytest_asyncio
from httpx import ASGITransport, AsyncClient

from app.api.dependencies import get_stocks_service, get_uow, verify_b2c_api_key
from app.core.exceptions import InsufficientStockError
from app.domain.entities.inventory import Product, Warehouse
from app.domain.entities.retail_points import RetailPoint
from app.domain.entities.stocks import Stock, StockTransaction
from app.domain.enums import (
    StockReferenceType,
    StockTransactionType,
    TransactionActorType,
)
from app.main import app

TEST_API_KEY = "v_b2c_test_secret_key_12345"


@pytest.fixture
def mock_stocks_service():
    return AsyncMock()


@pytest.fixture
def mock_uow():
    uow = AsyncMock()
    uow.warehouses = AsyncMock()
    uow.products = AsyncMock()
    uow.stocks = AsyncMock()
    uow.stock_transactions = AsyncMock()
    uow.retail_points = AsyncMock()
    uow.commit = AsyncMock()
    uow.rollback = AsyncMock()
    return uow


@pytest.fixture(autouse=True)
def override_deps(mock_stocks_service, mock_uow):
    from typing import Annotated

    from fastapi import Depends, HTTPException, status

    from app.api.dependencies import b2c_api_key_header

    app.dependency_overrides[get_stocks_service] = lambda: mock_stocks_service
    app.dependency_overrides[get_uow] = lambda: mock_uow

    async def _mock_verify_api_key(
        api_key: Annotated[str | None, Depends(b2c_api_key_header)] = None,
    ):
        if not api_key or api_key != TEST_API_KEY:
            raise HTTPException(
                status_code=status.HTTP_401_UNAUTHORIZED, detail="Invalid API Key"
            )
        return api_key

    app.dependency_overrides[verify_b2c_api_key] = _mock_verify_api_key
    yield
    app.dependency_overrides.clear()


@pytest_asyncio.fixture
async def client():
    transport = ASGITransport(app=app)
    async with AsyncClient(transport=transport, base_url="http://test") as ac:
        yield ac


@pytest.mark.asyncio
async def test_b2c_auth_required(client: AsyncClient):
    # Without header -> 401
    resp = await client.post(
        "/api/v1/b2c/stocks/check",
        json={"warehouse_id": str(uuid4()), "skus": ["SKU-1"]},
    )
    assert resp.status_code == 401

    # With invalid header -> 401
    resp = await client.post(
        "/api/v1/b2c/stocks/check",
        headers={"X-API-Key": "wrong-key"},
        json={"warehouse_id": str(uuid4()), "skus": ["SKU-1"]},
    )
    assert resp.status_code == 401


@pytest.mark.asyncio
async def test_b2c_check_stocks(client: AsyncClient, mock_uow):
    wh_id = uuid4()
    p1_id = uuid4()
    p2_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.products.list_by_skus.return_value = [
        Product(
            id=p1_id,
            category_id=uuid4(),
            name="Cleaner",
            sku="SKU-01",
            price=Decimal(50000),
        ),
        Product(
            id=p2_id,
            category_id=uuid4(),
            name="Soap",
            sku="SKU-02",
            price=Decimal(20000),
        ),
    ]
    mock_uow.stocks.list_by_warehouse_and_products.return_value = [
        Stock(warehouse_id=wh_id, product_id=p1_id, quantity=10, reserved_quantity=2),
        Stock(warehouse_id=wh_id, product_id=p2_id, quantity=5, reserved_quantity=5),
    ]

    resp = await client.post(
        "/api/v1/b2c/stocks/check",
        headers={"X-API-Key": TEST_API_KEY},
        json={"warehouse_id": str(wh_id), "skus": ["SKU-01", "SKU-02"]},
    )

    assert resp.status_code == 200
    data = resp.json()
    assert data["warehouse_id"] == str(wh_id)
    assert len(data["items"]) == 2
    # SKU-01: 10 - 2 = 8 available
    assert data["items"][0]["sku"] == "SKU-01"
    assert data["items"][0]["available_quantity"] == 8
    # SKU-02: 5 - 5 = 0 available
    assert data["items"][1]["sku"] == "SKU-02"
    assert data["items"][1]["available_quantity"] == 0


@pytest.mark.asyncio
async def test_b2c_reserve_stocks_success(
    client: AsyncClient, mock_uow, mock_stocks_service
):
    wh_id = uuid4()
    p_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.stock_transactions.list_by_reference.return_value = []
    mock_uow.products.list_by_skus.return_value = [
        Product(
            id=p_id,
            category_id=uuid4(),
            name="Cleaner",
            sku="SKU-01",
            price=Decimal(50000),
        ),
    ]
    mock_stocks_service.reserve_stocks_batch.return_value = []

    resp = await client.post(
        "/api/v1/b2c/stocks/reserve",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 3}],
        },
    )

    assert resp.status_code == 200
    data = resp.json()
    assert data["status"] == "success"
    assert data["reference_id"] == str(order_id)
    mock_stocks_service.reserve_stocks_batch.assert_called_once()
    mock_uow.commit.assert_called_once()


@pytest.mark.asyncio
async def test_b2c_reserve_stocks_idempotency(
    client: AsyncClient, mock_uow, mock_stocks_service
):
    wh_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    # Return existing reservation transaction
    mock_uow.stock_transactions.list_by_reference.return_value = [
        StockTransaction(
            warehouse_id=wh_id,
            product_id=uuid4(),
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=order_id,
            actor_type=TransactionActorType.SYSTEM,
        )
    ]

    resp = await client.post(
        "/api/v1/b2c/stocks/reserve",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 3}],
        },
    )

    assert resp.status_code == 200
    data = resp.json()
    assert "Already reserved" in data["message"]
    # Service should NOT be called again
    mock_stocks_service.reserve_stocks_batch.assert_not_called()


@pytest.mark.asyncio
async def test_b2c_reserve_stocks_insufficient(
    client: AsyncClient, mock_uow, mock_stocks_service
):
    wh_id = uuid4()
    p_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.stock_transactions.list_by_reference.return_value = []
    mock_uow.products.list_by_skus.return_value = [
        Product(
            id=p_id,
            category_id=uuid4(),
            name="Cleaner",
            sku="SKU-01",
            price=Decimal(50000),
        ),
    ]
    mock_stocks_service.reserve_stocks_batch.side_effect = InsufficientStockError(
        "Insufficient stock: available=1, required=5"
    )

    resp = await client.post(
        "/api/v1/b2c/stocks/reserve",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 5}],
        },
    )

    assert resp.status_code == 409
    data = resp.json()
    assert data["detail"]["error"] == "insufficient_stock"
    assert data["detail"]["sku"] == "SKU-01"
    assert data["detail"]["requested"] == 5
    assert data["detail"]["available"] == 1
    assert data["detail"]["items"] == [
        {"sku": "SKU-01", "requested": 5, "available": 1}
    ]
    mock_uow.rollback.assert_called_once()


@pytest.mark.asyncio
async def test_b2c_release_stocks(client: AsyncClient, mock_uow, mock_stocks_service):
    wh_id = uuid4()
    p_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.stock_transactions.list_by_reference.return_value = [
        StockTransaction(
            warehouse_id=wh_id,
            product_id=p_id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=order_id,
        )
    ]
    mock_uow.products.list_by_skus.return_value = [
        Product(
            id=p_id,
            category_id=uuid4(),
            name="Cleaner",
            sku="SKU-01",
            price=Decimal(50000),
        ),
    ]

    resp = await client.post(
        "/api/v1/b2c/stocks/release",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 2}],
        },
    )

    assert resp.status_code == 200
    mock_stocks_service.release_reservations_batch.assert_called_once()
    mock_uow.commit.assert_called_once()


@pytest.mark.asyncio
async def test_b2c_release_without_reservation_fails(
    client: AsyncClient, mock_uow, mock_stocks_service
):
    wh_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.stock_transactions.list_by_reference.return_value = []

    resp = await client.post(
        "/api/v1/b2c/stocks/release",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 2}],
        },
    )

    assert resp.status_code == 404
    assert "No active reservation found" in resp.json()["detail"]
    mock_stocks_service.release_reservations_batch.assert_not_called()


@pytest.mark.asyncio
async def test_b2c_commit_stocks(client: AsyncClient, mock_uow, mock_stocks_service):
    wh_id = uuid4()
    p_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.stock_transactions.list_by_reference.return_value = [
        StockTransaction(
            warehouse_id=wh_id,
            product_id=p_id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=order_id,
        )
    ]
    mock_uow.products.list_by_skus.return_value = [
        Product(
            id=p_id,
            category_id=uuid4(),
            name="Cleaner",
            sku="SKU-01",
            price=Decimal(50000),
        ),
    ]

    resp = await client.post(
        "/api/v1/b2c/stocks/commit",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 2}],
        },
    )

    assert resp.status_code == 200
    mock_stocks_service.confirm_sales_batch.assert_called_once()
    mock_uow.commit.assert_called_once()


@pytest.mark.asyncio
async def test_b2c_commit_without_reservation_fails(
    client: AsyncClient, mock_uow, mock_stocks_service
):
    wh_id = uuid4()
    order_id = uuid4()

    mock_uow.warehouses.get_by_id.return_value = Warehouse(
        id=wh_id, name="Main Warehouse", is_active=True
    )
    mock_uow.stock_transactions.list_by_reference.return_value = []

    resp = await client.post(
        "/api/v1/b2c/stocks/commit",
        headers={"X-API-Key": TEST_API_KEY},
        json={
            "warehouse_id": str(wh_id),
            "reference_id": str(order_id),
            "items": [{"sku": "SKU-01", "quantity": 2}],
        },
    )

    assert resp.status_code == 404
    assert "No active reservation found" in resp.json()["detail"]
    mock_stocks_service.confirm_sales_batch.assert_not_called()


@pytest.mark.asyncio
async def test_b2c_retail_points(client: AsyncClient, mock_uow):
    mock_uow.retail_points.list_all.return_value = [
        RetailPoint(
            id=uuid4(),
            name="Point A",
            address="Street 1",
            landmark="Near Metro",
            latitude=Decimal("41.311081"),
            longitude=Decimal("69.240562"),
        )
    ]

    resp = await client.get(
        "/api/v1/b2c/retail-points",
        headers={"X-API-Key": TEST_API_KEY},
    )

    assert resp.status_code == 200
    data = resp.json()
    assert len(data) == 1
    assert data[0]["name"] == "Point A"
    assert data[0]["latitude"] == "41.311081"
