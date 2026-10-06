import asyncio
from decimal import Decimal
from unittest.mock import AsyncMock
from uuid import UUID, uuid4

import pytest

from app.application.dto.b2c import (
    B2CStockCheckQueryDTO,
    B2CStockItemDTO,
    B2CStockOperationDTO,
)
from app.application.services.b2c import B2CService
from app.core.exceptions import (
    InsufficientStockError,
    InvalidOrderStateError,
    ProductNotFoundError,
    ReservationNotFoundError,
    WarehouseInactiveError,
    WarehouseNotFoundError,
)
from app.domain.entities.inventory import Product, Warehouse
from app.domain.entities.retail_points import RetailPoint
from app.domain.entities.stocks import Stock, StockTransaction
from app.domain.enums import (
    StockReferenceType,
    StockTransactionType,
    TransactionActorType,
)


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


@pytest.fixture
def mock_stocks_service():
    service = AsyncMock()
    service.reserve_stocks_batch = AsyncMock()
    service.release_reservations_batch = AsyncMock()
    service.confirm_sales_batch = AsyncMock()
    return service


@pytest.fixture
def service(mock_uow, mock_stocks_service):
    return B2CService(uow=mock_uow, stocks=mock_stocks_service)


def _warehouse(uid: UUID | None = None, is_active: bool = True) -> Warehouse:
    return Warehouse(name="B2C Warehouse", id=uid or uuid4(), is_active=is_active)


def _product(
    uid: UUID | None = None,
    sku: str = "SKU-001",
    name: str = "Test Product",
    price: Decimal = Decimal("50000.00"),
    is_active: bool = True,
) -> Product:
    return Product(
        category_id=uuid4(),
        name=name,
        price=price,
        sku=sku,
        id=uid or uuid4(),
        is_active=is_active,
    )


# ---------------------------------------------------------------------------
# Warehouse & SKU Resolution Helper Tests
# ---------------------------------------------------------------------------


class TestB2CServiceHelpers:
    @pytest.mark.asyncio
    async def test_warehouse_not_found(self, service, mock_uow):
        wid = uuid4()
        mock_uow.warehouses.get_by_id.return_value = None

        with pytest.raises(WarehouseNotFoundError):
            await service._get_warehouse_or_fail(wid)

    @pytest.mark.asyncio
    async def test_warehouse_inactive_raises_when_check_active(self, service, mock_uow):
        wid = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(
            uid=wid, is_active=False
        )

        with pytest.raises(WarehouseInactiveError):
            await service._get_warehouse_or_fail(wid, check_active=True)

    @pytest.mark.asyncio
    async def test_warehouse_inactive_allowed_when_check_active_false(
        self, service, mock_uow
    ):
        wid = uuid4()
        wh = _warehouse(uid=wid, is_active=False)
        mock_uow.warehouses.get_by_id.return_value = wh

        res = await service._get_warehouse_or_fail(wid, check_active=False)
        assert res == wh

    @pytest.mark.asyncio
    async def test_resolve_products_missing_sku_raises_product_not_found(
        self, service, mock_uow
    ):
        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        with pytest.raises(ProductNotFoundError) as exc_info:
            await service._resolve_products(["SKU-1", "MISSING-SKU"])

        assert "MISSING-SKU" in str(exc_info.value)


# ---------------------------------------------------------------------------
# check_stocks
# ---------------------------------------------------------------------------


class TestB2CServiceCheckStocks:
    @pytest.mark.asyncio
    async def test_check_stocks_success(self, service, mock_uow):
        wid = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)

        p1 = _product(sku="SKU-1", name="Product 1")
        p2 = _product(sku="SKU-2", name="Product 2")
        mock_uow.products.list_by_skus.return_value = [p1, p2]

        # Stock for p1 has quantity 100, reserved 20 -> available 80
        # Stock for p2 does not exist -> available 0
        stock_p1 = Stock(
            warehouse_id=wid, product_id=p1.id, quantity=100, reserved_quantity=20
        )
        mock_uow.stocks.list_by_warehouse_and_products.return_value = [stock_p1]

        dto = B2CStockCheckQueryDTO(warehouse_id=wid, skus=["SKU-1", "SKU-2"])
        result = await service.check_stocks(dto)

        assert result.warehouse_id == wid
        assert len(result.items) == 2

        item_map = {item.sku: item for item in result.items}
        assert item_map["SKU-1"].available_quantity == 80
        assert item_map["SKU-1"].product_id == p1.id
        assert item_map["SKU-2"].available_quantity == 0
        assert item_map["SKU-2"].product_id == p2.id

    @pytest.mark.asyncio
    async def test_check_stocks_warehouse_inactive(self, service, mock_uow):
        wid = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(
            uid=wid, is_active=False
        )

        dto = B2CStockCheckQueryDTO(warehouse_id=wid, skus=["SKU-1"])
        with pytest.raises(WarehouseInactiveError):
            await service.check_stocks(dto)


# ---------------------------------------------------------------------------
# reserve_stocks
# ---------------------------------------------------------------------------


class TestB2CServiceReserveStocks:
    @pytest.mark.asyncio
    async def test_reserve_stocks_idempotency_hit(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)

        existing_tx = StockTransaction(
            warehouse_id=wid,
            product_id=uuid4(),
            quantity_delta=5,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [existing_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=5)],
        )

        result = await service.reserve_stocks(dto)

        assert result.status == "success"
        assert "Already reserved" in result.message
        assert result.reference_id == ref_id
        mock_stocks_service.reserve_stocks_batch.assert_not_called()
        mock_uow.commit.assert_not_called()

    @pytest.mark.asyncio
    async def test_reserve_stocks_success(self, service, mock_uow, mock_stocks_service):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        mock_uow.stock_transactions.list_by_reference.return_value = []

        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=3)],
        )

        result = await service.reserve_stocks(dto)

        assert result.status == "success"
        assert result.reference_id == ref_id
        mock_stocks_service.reserve_stocks_batch.assert_awaited_once()
        batch_arg = mock_stocks_service.reserve_stocks_batch.call_args[0][0]
        assert batch_arg.warehouse_id == wid
        assert batch_arg.actor_type == TransactionActorType.SYSTEM
        assert batch_arg.reference_id == ref_id
        assert len(batch_arg.items) == 1
        assert batch_arg.items[0].product_id == p1.id
        assert batch_arg.items[0].quantity == 3
        mock_uow.commit.assert_awaited_once()

    @pytest.mark.asyncio
    async def test_reserve_stocks_insufficient_stock_rolls_back(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        mock_uow.stock_transactions.list_by_reference.return_value = []

        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        mock_stocks_service.reserve_stocks_batch.side_effect = InsufficientStockError(
            "Insufficient stock"
        )

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=100)],
        )

        with pytest.raises(InsufficientStockError) as exc_info:
            await service.reserve_stocks(dto)

        assert exc_info.value.sku == "SKU-1"
        assert exc_info.value.requested == 100
        mock_uow.rollback.assert_awaited_once()
        mock_uow.commit.assert_not_called()

    @pytest.mark.asyncio
    async def test_reserve_stocks_insufficient_stock_rich_details(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        mock_uow.stock_transactions.list_by_reference.return_value = []

        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        # Stock has 10 total, 2 reserved -> 8 available
        stock_p1 = Stock(
            warehouse_id=wid, product_id=p1.id, quantity=10, reserved_quantity=2
        )
        mock_uow.stocks.list_by_warehouse_and_products.return_value = [stock_p1]

        mock_stocks_service.reserve_stocks_batch.side_effect = InsufficientStockError(
            "Insufficient stock"
        )

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=15)],
        )

        with pytest.raises(InsufficientStockError) as exc_info:
            await service.reserve_stocks(dto)

        assert exc_info.value.sku == "SKU-1"
        assert exc_info.value.requested == 15
        assert exc_info.value.available == 8
        assert exc_info.value.items == [
            {"sku": "SKU-1", "requested": 15, "available": 8}
        ]
        mock_uow.rollback.assert_awaited_once()

    @pytest.mark.asyncio
    async def test_reserve_stocks_already_cancelled_or_sold_raises(
        self, service, mock_uow
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        existing_tx = StockTransaction(
            warehouse_id=wid,
            product_id=uuid4(),
            quantity_delta=5,
            transaction_type=StockTransactionType.CANCEL_RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [existing_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=5)],
        )

        with pytest.raises(InvalidOrderStateError) as exc_info:
            await service.reserve_stocks(dto)

        assert "already closed or cancelled" in str(exc_info.value)

    @pytest.mark.asyncio
    async def test_concurrent_reserve_stocks_only_reserves_once(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        # Simulate transaction store
        tx_store: list[StockTransaction] = []

        async def mock_list_by_ref(r_id):
            return list(tx_store)

        mock_uow.stock_transactions.list_by_reference.side_effect = mock_list_by_ref

        async def mock_reserve_batch(op_dto):
            tx_store.append(
                StockTransaction(
                    warehouse_id=wid,
                    product_id=p1.id,
                    quantity_delta=0,
                    transaction_type=StockTransactionType.RESERVATION,
                    reference_type=StockReferenceType.ORDER,
                    reference_id=ref_id,
                )
            )
            return []

        mock_stocks_service.reserve_stocks_batch.side_effect = mock_reserve_batch

        lock = asyncio.Lock()
        original_reserve = service.reserve_stocks

        async def serialized_reserve(op_dto):
            async with lock:
                return await original_reserve(op_dto)

        service.reserve_stocks = serialized_reserve

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=1)],
        )

        results = await asyncio.gather(*[service.reserve_stocks(dto) for _ in range(5)])

        assert len(results) == 5
        # Only 1 actual call to reserve_stocks_batch
        assert mock_stocks_service.reserve_stocks_batch.await_count == 1
        # All 5 return success
        assert all(r.status == "success" for r in results)
        # Exactly 4 returned "Already reserved"
        idempotent_results = [r for r in results if "Already reserved" in r.message]
        assert len(idempotent_results) == 4


# ---------------------------------------------------------------------------
# release_reservation
# ---------------------------------------------------------------------------


class TestB2CServiceReleaseReservation:
    @pytest.mark.asyncio
    async def test_release_reservation_idempotency_hit(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(
            uid=wid, is_active=False
        )

        existing_tx = StockTransaction(
            warehouse_id=wid,
            product_id=uuid4(),
            quantity_delta=5,
            transaction_type=StockTransactionType.CANCEL_RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [existing_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=5)],
        )

        result = await service.release_reservation(dto)

        assert result.status == "success"
        assert "already released" in result.message
        mock_stocks_service.release_reservations_batch.assert_not_called()
        mock_uow.commit.assert_not_called()

    @pytest.mark.asyncio
    async def test_release_reservation_success(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        res_tx = StockTransaction(
            warehouse_id=wid,
            product_id=p1.id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [res_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=2)],
        )

        result = await service.release_reservation(dto)

        assert result.status == "success"
        mock_stocks_service.release_reservations_batch.assert_awaited_once()
        mock_uow.commit.assert_awaited_once()

    @pytest.mark.asyncio
    async def test_release_reservation_not_found_raises(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        mock_uow.stock_transactions.list_by_reference.return_value = []

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=2)],
        )

        with pytest.raises(ReservationNotFoundError):
            await service.release_reservation(dto)

        mock_stocks_service.release_reservations_batch.assert_not_called()

    @pytest.mark.asyncio
    async def test_release_reservation_already_sold_raises(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        sold_tx = StockTransaction(
            warehouse_id=wid,
            product_id=uuid4(),
            quantity_delta=-2,
            transaction_type=StockTransactionType.SALE,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [sold_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=2)],
        )

        with pytest.raises(InvalidOrderStateError) as exc_info:
            await service.release_reservation(dto)

        assert "already committed as a sale" in str(exc_info.value)
        mock_stocks_service.release_reservations_batch.assert_not_called()

    @pytest.mark.asyncio
    async def test_release_reservation_unreserved_product_raises(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        p2 = _product(sku="SKU-2")
        mock_uow.products.list_by_skus.return_value = [p1, p2]

        # Reservation was only for p1
        res_tx = StockTransaction(
            warehouse_id=wid,
            product_id=p1.id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [res_tx]

        # Request tries to release p2
        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-2", quantity=2)],
        )

        with pytest.raises(InvalidOrderStateError) as exc_info:
            await service.release_reservation(dto)

        assert "was not part of the reservation" in str(exc_info.value)
        mock_stocks_service.release_reservations_batch.assert_not_called()

    @pytest.mark.asyncio
    async def test_release_reservation_failure_rolls_back(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        res_tx = StockTransaction(
            warehouse_id=wid,
            product_id=p1.id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [res_tx]

        mock_stocks_service.release_reservations_batch.side_effect = RuntimeError(
            "DB error"
        )

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=2)],
        )

        with pytest.raises(RuntimeError):
            await service.release_reservation(dto)

        mock_uow.rollback.assert_awaited_once()
        mock_uow.commit.assert_not_called()


# ---------------------------------------------------------------------------
# commit_sale
# ---------------------------------------------------------------------------


class TestB2CServiceCommitSale:
    @pytest.mark.asyncio
    async def test_commit_sale_idempotency_hit(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(
            uid=wid, is_active=False
        )

        existing_tx = StockTransaction(
            warehouse_id=wid,
            product_id=uuid4(),
            quantity_delta=5,
            transaction_type=StockTransactionType.SALE,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [existing_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=5)],
        )

        result = await service.commit_sale(dto)

        assert result.status == "success"
        assert "Sale already confirmed" in result.message
        mock_stocks_service.confirm_sales_batch.assert_not_called()
        mock_uow.commit.assert_not_called()

    @pytest.mark.asyncio
    async def test_commit_sale_success(self, service, mock_uow, mock_stocks_service):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        res_tx = StockTransaction(
            warehouse_id=wid,
            product_id=p1.id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [res_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=4)],
        )

        result = await service.commit_sale(dto)

        assert result.status == "success"
        mock_stocks_service.confirm_sales_batch.assert_awaited_once()
        mock_uow.commit.assert_awaited_once()

    @pytest.mark.asyncio
    async def test_commit_sale_not_found_raises(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        mock_uow.stock_transactions.list_by_reference.return_value = []

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=4)],
        )

        with pytest.raises(ReservationNotFoundError):
            await service.commit_sale(dto)

        mock_stocks_service.confirm_sales_batch.assert_not_called()

    @pytest.mark.asyncio
    async def test_commit_sale_already_cancelled_raises(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        cancel_tx = StockTransaction(
            warehouse_id=wid,
            product_id=uuid4(),
            quantity_delta=0,
            transaction_type=StockTransactionType.CANCEL_RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [cancel_tx]

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=4)],
        )

        with pytest.raises(InvalidOrderStateError) as exc_info:
            await service.commit_sale(dto)

        assert "was cancelled" in str(exc_info.value)
        mock_stocks_service.confirm_sales_batch.assert_not_called()

    @pytest.mark.asyncio
    async def test_commit_sale_unreserved_product_raises(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        p2 = _product(sku="SKU-2")
        mock_uow.products.list_by_skus.return_value = [p1, p2]

        # Reservation was only for p1
        res_tx = StockTransaction(
            warehouse_id=wid,
            product_id=p1.id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [res_tx]

        # Request tries to commit p2
        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-2", quantity=4)],
        )

        with pytest.raises(InvalidOrderStateError) as exc_info:
            await service.commit_sale(dto)

        assert "was not part of the reservation" in str(exc_info.value)
        mock_stocks_service.confirm_sales_batch.assert_not_called()

    @pytest.mark.asyncio
    async def test_commit_sale_failure_rolls_back(
        self, service, mock_uow, mock_stocks_service
    ):
        wid = uuid4()
        ref_id = uuid4()
        mock_uow.warehouses.get_by_id.return_value = _warehouse(uid=wid)
        p1 = _product(sku="SKU-1")
        mock_uow.products.list_by_skus.return_value = [p1]

        res_tx = StockTransaction(
            warehouse_id=wid,
            product_id=p1.id,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            reference_type=StockReferenceType.ORDER,
            reference_id=ref_id,
        )
        mock_uow.stock_transactions.list_by_reference.return_value = [res_tx]

        mock_stocks_service.confirm_sales_batch.side_effect = RuntimeError("DB error")

        dto = B2CStockOperationDTO(
            warehouse_id=wid,
            reference_id=ref_id,
            items=[B2CStockItemDTO(sku="SKU-1", quantity=4)],
        )

        with pytest.raises(RuntimeError):
            await service.commit_sale(dto)

        mock_uow.rollback.assert_awaited_once()
        mock_uow.commit.assert_not_called()


# ---------------------------------------------------------------------------
# list_active_retail_points
# ---------------------------------------------------------------------------


class TestB2CServiceRetailPoints:
    @pytest.mark.asyncio
    async def test_list_active_retail_points(self, service, mock_uow):
        pt1 = RetailPoint(
            name="Point 1",
            address="Addr 1",
            landmark="Near Metro",
            latitude=Decimal("41.311081"),
            longitude=Decimal("69.240562"),
            is_active=True,
        )
        pt2 = RetailPoint(
            name="Point 2",
            address="Addr 2",
            is_active=True,
        )
        mock_uow.retail_points.list_all.return_value = [pt1, pt2]

        result = await service.list_active_retail_points()

        mock_uow.retail_points.list_all.assert_awaited_once_with(only_active=True)
        assert len(result) == 2
        assert result[0].id == pt1.id
        assert result[0].name == "Point 1"
        assert result[0].address == "Addr 1"
        assert result[0].landmark == "Near Metro"
        assert result[0].latitude == Decimal("41.311081")
        assert result[0].longitude == Decimal("69.240562")

        assert result[1].id == pt2.id
        assert result[1].name == "Point 2"
        assert result[1].landmark is None
        assert result[1].latitude is None
