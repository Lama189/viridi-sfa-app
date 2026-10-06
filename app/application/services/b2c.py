import re
from typing import Any
from uuid import UUID

from app.application.dto.b2c import (
    B2CProductStockDTO,
    B2CRetailPointDTO,
    B2CStockCheckQueryDTO,
    B2CStockCheckResultDTO,
    B2CStockOperationDTO,
    B2CStockOperationResultDTO,
)
from app.application.dto.stocks import StockBatchItemDTO, StockBatchOperationDTO
from app.application.interfaces.services.b2c import IB2CService
from app.application.interfaces.services.stocks import IStockService
from app.application.interfaces.uow import IUnitOfWork
from app.core.exceptions import (
    B2CInsufficientStockError,
    InsufficientStockError,
    InvalidOrderStateError,
    ProductNotFoundError,
    ReservationNotFoundError,
    StockNotFoundError,
    WarehouseInactiveError,
    WarehouseNotFoundError,
)
from app.domain.entities.inventory import Product, Warehouse
from app.domain.enums import (
    StockReferenceType,
    StockTransactionType,
    TransactionActorType,
)


class B2CService(IB2CService):
    def __init__(self, uow: IUnitOfWork, stocks: IStockService) -> None:
        self._uow = uow
        self._stocks = stocks

    async def _get_warehouse_or_fail(
        self, warehouse_id: UUID, check_active: bool = True
    ) -> Warehouse:
        warehouse = await self._uow.warehouses.get_by_id(warehouse_id)
        if not warehouse:
            raise WarehouseNotFoundError(f"Warehouse {warehouse_id} not found")
        if check_active and not warehouse.is_active:
            raise WarehouseInactiveError(f"Warehouse {warehouse_id} is inactive")
        return warehouse

    async def _resolve_products(self, skus: list[str]) -> dict[str, Product]:
        products = await self._uow.products.list_by_skus(skus)
        sku_to_product = {p.sku: p for p in products if p.sku}

        missing_skus = set(skus) - set(sku_to_product.keys())
        if missing_skus:
            raise ProductNotFoundError(
                f"Products not found for SKUs: {sorted(missing_skus)}"
            )

        return sku_to_product

    async def check_stocks(self, dto: B2CStockCheckQueryDTO) -> B2CStockCheckResultDTO:
        await self._get_warehouse_or_fail(dto.warehouse_id, check_active=True)

        products = await self._uow.products.list_by_skus(dto.skus)
        product_ids = [p.id for p in products]

        stocks = await self._uow.stocks.list_by_warehouse_and_products(
            warehouse_id=dto.warehouse_id,
            product_ids=product_ids,
        )
        stocks_map = {s.product_id: s for s in stocks}

        items: list[B2CProductStockDTO] = []
        for p in products:
            stock = stocks_map.get(p.id)
            available = (stock.quantity - stock.reserved_quantity) if stock else 0
            items.append(
                B2CProductStockDTO(
                    sku=p.sku or "",
                    product_id=p.id,
                    name=p.name,
                    price=p.price,
                    available_quantity=max(0, available),
                )
            )

        return B2CStockCheckResultDTO(warehouse_id=dto.warehouse_id, items=items)

    async def reserve_stocks(
        self, dto: B2CStockOperationDTO
    ) -> B2CStockOperationResultDTO:
        await self._get_warehouse_or_fail(dto.warehouse_id, check_active=True)

        await self._uow.stock_transactions.acquire_reference_lock(dto.reference_id)

        existing_txs = await self._uow.stock_transactions.list_by_reference(
            dto.reference_id
        )
        if any(
            tx.transaction_type == StockTransactionType.RESERVATION
            for tx in existing_txs
        ):
            return B2CStockOperationResultDTO(
                status="success",
                message="Already reserved (idempotent request)",
                reference_id=dto.reference_id,
                warehouse_id=dto.warehouse_id,
            )

        if any(
            tx.transaction_type
            in (
                StockTransactionType.CANCEL_RESERVATION,
                StockTransactionType.SALE,
            )
            for tx in existing_txs
        ):
            raise InvalidOrderStateError(
                f"Cannot reserve stock: order '{dto.reference_id}' is already closed or cancelled"
            )

        skus = [item.sku for item in dto.items]
        sku_to_product = await self._resolve_products(skus)

        batch_items = [
            StockBatchItemDTO(
                product_id=sku_to_product[item.sku].id,
                quantity=item.quantity,
            )
            for item in dto.items
        ]
        operation_dto = StockBatchOperationDTO(
            warehouse_id=dto.warehouse_id,
            items=batch_items,
            actor_type=TransactionActorType.SYSTEM,
            reference_type=StockReferenceType.ORDER,
            reference_id=dto.reference_id,
        )

        try:
            await self._stocks.reserve_stocks_batch(operation_dto)
            await self._uow.commit()
        except (InsufficientStockError, StockNotFoundError) as exc:
            await self._uow.rollback()

            product_ids = [sku_to_product[item.sku].id for item in dto.items]
            try:
                stocks = await self._uow.stocks.list_by_warehouse_and_products(
                    warehouse_id=dto.warehouse_id,
                    product_ids=product_ids,
                )
                if not isinstance(stocks, list):
                    stocks = []
            except RuntimeError, ValueError, TypeError:
                stocks = []

            stocks_map = {s.product_id: s for s in stocks}
            insufficient_items: list[dict[str, Any]] = []

            for item in dto.items:
                product = sku_to_product.get(item.sku)
                if not product:
                    continue
                stock = stocks_map.get(product.id)
                if stock is not None:
                    available = max(0, stock.quantity - stock.reserved_quantity)
                else:
                    match = re.search(r"available=(\d+)", str(exc))
                    available = int(match.group(1)) if match else 0

                if available < item.quantity:
                    insufficient_items.append(
                        {
                            "sku": item.sku,
                            "requested": item.quantity,
                            "available": available,
                        }
                    )

            if not insufficient_items and dto.items:
                match = re.search(r"available=(\d+),\s*required=(\d+)", str(exc))
                if match:
                    avail_val = int(match.group(1))
                    req_val = int(match.group(2))
                else:
                    avail_val = 0
                    req_val = dto.items[0].quantity

                insufficient_items.append(
                    {
                        "sku": dto.items[0].sku,
                        "requested": req_val,
                        "available": avail_val,
                    }
                )

            first = (
                insufficient_items[0]
                if insufficient_items
                else {
                    "sku": dto.items[0].sku if dto.items else "unknown",
                    "requested": dto.items[0].quantity if dto.items else 0,
                    "available": 0,
                }
            )

            raise B2CInsufficientStockError(
                message=(
                    f"Insufficient stock for SKU '{first['sku']}': "
                    f"requested {first['requested']}, available {first['available']}"
                ),
                sku=first["sku"],
                requested=first["requested"],
                available=first["available"],
                items=insufficient_items,
            ) from exc
        except Exception:
            await self._uow.rollback()
            raise

        return B2CStockOperationResultDTO(
            status="success",
            message="Stock reserved successfully",
            reference_id=dto.reference_id,
            warehouse_id=dto.warehouse_id,
        )

    async def release_reservation(
        self, dto: B2CStockOperationDTO
    ) -> B2CStockOperationResultDTO:
        await self._get_warehouse_or_fail(dto.warehouse_id, check_active=False)

        await self._uow.stock_transactions.acquire_reference_lock(dto.reference_id)

        existing_txs = await self._uow.stock_transactions.list_by_reference(
            dto.reference_id
        )
        if any(
            tx.transaction_type == StockTransactionType.CANCEL_RESERVATION
            for tx in existing_txs
        ):
            return B2CStockOperationResultDTO(
                status="success",
                message="Reservation already released",
                reference_id=dto.reference_id,
                warehouse_id=dto.warehouse_id,
            )

        if any(tx.transaction_type == StockTransactionType.SALE for tx in existing_txs):
            raise InvalidOrderStateError(
                f"Cannot release reservation: order '{dto.reference_id}' was already committed as a sale"
            )

        reservation_txs = [
            tx
            for tx in existing_txs
            if tx.transaction_type == StockTransactionType.RESERVATION
        ]
        if not reservation_txs:
            raise ReservationNotFoundError(
                f"No active reservation found for reference_id '{dto.reference_id}'"
            )

        skus = [item.sku for item in dto.items]
        sku_to_product = await self._resolve_products(skus)

        reserved_product_ids = {tx.product_id for tx in reservation_txs}
        for item in dto.items:
            prod = sku_to_product[item.sku]
            if prod.id not in reserved_product_ids:
                raise InvalidOrderStateError(
                    f"Product '{item.sku}' was not part of the reservation for order '{dto.reference_id}'"
                )

        batch_items = [
            StockBatchItemDTO(
                product_id=sku_to_product[item.sku].id,
                quantity=item.quantity,
            )
            for item in dto.items
        ]
        operation_dto = StockBatchOperationDTO(
            warehouse_id=dto.warehouse_id,
            items=batch_items,
            actor_type=TransactionActorType.SYSTEM,
            reference_type=StockReferenceType.ORDER,
            reference_id=dto.reference_id,
        )

        try:
            await self._stocks.release_reservations_batch(operation_dto)
            await self._uow.commit()
        except Exception:
            await self._uow.rollback()
            raise

        return B2CStockOperationResultDTO(
            status="success",
            message="Reservation released successfully",
            reference_id=dto.reference_id,
            warehouse_id=dto.warehouse_id,
        )

    async def commit_sale(
        self, dto: B2CStockOperationDTO
    ) -> B2CStockOperationResultDTO:
        await self._get_warehouse_or_fail(dto.warehouse_id, check_active=False)

        await self._uow.stock_transactions.acquire_reference_lock(dto.reference_id)

        existing_txs = await self._uow.stock_transactions.list_by_reference(
            dto.reference_id
        )
        if any(tx.transaction_type == StockTransactionType.SALE for tx in existing_txs):
            return B2CStockOperationResultDTO(
                status="success",
                message="Sale already confirmed",
                reference_id=dto.reference_id,
                warehouse_id=dto.warehouse_id,
            )

        if any(
            tx.transaction_type == StockTransactionType.CANCEL_RESERVATION
            for tx in existing_txs
        ):
            raise InvalidOrderStateError(
                f"Cannot commit sale: reservation '{dto.reference_id}' was cancelled"
            )

        reservation_txs = [
            tx
            for tx in existing_txs
            if tx.transaction_type == StockTransactionType.RESERVATION
        ]
        if not reservation_txs:
            raise ReservationNotFoundError(
                f"No active reservation found for reference_id '{dto.reference_id}'"
            )

        skus = [item.sku for item in dto.items]
        sku_to_product = await self._resolve_products(skus)

        reserved_product_ids = {tx.product_id for tx in reservation_txs}
        for item in dto.items:
            prod = sku_to_product[item.sku]
            if prod.id not in reserved_product_ids:
                raise InvalidOrderStateError(
                    f"Product '{item.sku}' was not part of the reservation for order '{dto.reference_id}'"
                )

        batch_items = [
            StockBatchItemDTO(
                product_id=sku_to_product[item.sku].id,
                quantity=item.quantity,
            )
            for item in dto.items
        ]
        operation_dto = StockBatchOperationDTO(
            warehouse_id=dto.warehouse_id,
            items=batch_items,
            actor_type=TransactionActorType.SYSTEM,
            reference_type=StockReferenceType.ORDER,
            reference_id=dto.reference_id,
        )

        try:
            await self._stocks.confirm_sales_batch(operation_dto)
            await self._uow.commit()
        except Exception:
            await self._uow.rollback()
            raise

        return B2CStockOperationResultDTO(
            status="success",
            message="Sale confirmed and stock deducted successfully",
            reference_id=dto.reference_id,
            warehouse_id=dto.warehouse_id,
        )

    async def list_active_retail_points(self) -> list[B2CRetailPointDTO]:
        points = await self._uow.retail_points.list_all(only_active=True)
        return [
            B2CRetailPointDTO(
                id=p.id,
                name=p.name,
                address=p.address,
                landmark=p.landmark,
                latitude=p.latitude,
                longitude=p.longitude,
            )
            for p in points
        ]
