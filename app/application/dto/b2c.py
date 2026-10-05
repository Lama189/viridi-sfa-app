from dataclasses import dataclass
from decimal import Decimal
from uuid import UUID


@dataclass(slots=True, frozen=True)
class B2CStockCheckQueryDTO:
    warehouse_id: UUID
    skus: list[str]


@dataclass(slots=True, frozen=True)
class B2CProductStockDTO:
    sku: str
    product_id: UUID
    name: str
    price: Decimal
    available_quantity: int


@dataclass(slots=True, frozen=True)
class B2CStockCheckResultDTO:
    warehouse_id: UUID
    items: list[B2CProductStockDTO]


@dataclass(slots=True, frozen=True)
class B2CStockItemDTO:
    sku: str
    quantity: int


@dataclass(slots=True, frozen=True)
class B2CStockOperationDTO:
    warehouse_id: UUID
    reference_id: UUID
    items: list[B2CStockItemDTO]


@dataclass(slots=True, frozen=True)
class B2CStockOperationResultDTO:
    status: str
    message: str
    reference_id: UUID
    warehouse_id: UUID


@dataclass(slots=True, frozen=True)
class B2CRetailPointDTO:
    id: UUID
    name: str
    address: str
    landmark: str | None = None
    latitude: Decimal | None = None
    longitude: Decimal | None = None
