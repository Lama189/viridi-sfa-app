from decimal import Decimal
from uuid import UUID

from pydantic import BaseModel, Field


class B2CStockCheckRequest(BaseModel):
    warehouse_id: UUID = Field(
        ..., description="ID склада, с которого проверяются остатки"
    )
    skus: list[str] = Field(
        ...,
        min_length=1,
        max_length=100,
        description="Список артикулов товаров для проверки остатков",
        examples=[["SKU-001", "SKU-002"]],
    )


class B2CProductStockItem(BaseModel):
    sku: str = Field(description="Уникальный артикул товара")
    product_id: UUID = Field(description="ID товара в системе")
    name: str = Field(description="Название товара")
    price: Decimal = Field(description="Базовая цена товара (UZS)")
    available_quantity: int = Field(
        description="Доступное количество к продаже (физический остаток минус брони)"
    )


class B2CStockCheckResponse(BaseModel):
    warehouse_id: UUID
    items: list[B2CProductStockItem]


class B2CStockItemRequest(BaseModel):
    sku: str = Field(..., min_length=1, description="Артикул товара")
    quantity: int = Field(..., gt=0, description="Количество единиц (строго > 0)")


class B2CStockOperationRequest(BaseModel):
    warehouse_id: UUID = Field(..., description="ID склада")
    reference_id: UUID = Field(
        ...,
        description="Уникальный UUID заказа B2C (служит идемпотентным ключом)",
        examples=["550e8400-e29b-41d4-a716-446655440000"],
    )
    items: list[B2CStockItemRequest] = Field(
        ...,
        min_length=1,
        description="Список позиций с артикулами и количеством",
    )


class B2CStockOperationResponse(BaseModel):
    status: str = Field(default="success", description="Статус операции")
    message: str = Field(description="Описание результата")
    reference_id: UUID = Field(description="UUID заказа B2C")
    warehouse_id: UUID = Field(description="ID склада")


class B2CRetailPointItem(BaseModel):
    id: UUID
    name: str
    address: str
    landmark: str | None = None
    latitude: Decimal | None = None
    longitude: Decimal | None = None

    model_config = {"from_attributes": True}


class B2CInsufficientStockItem(BaseModel):
    sku: str = Field(description="Уникальный артикул товара")
    requested: int = Field(description="Запрошенное количество")
    available: int = Field(description="Фактически доступный остаток на складе")


class B2CInsufficientStockDetail(BaseModel):
    error: str = Field(default="insufficient_stock", description="Код ошибки")
    message: str = Field(description="Человекочитаемое описание")
    sku: str = Field(description="Артикул проблемного товара")
    requested: int = Field(description="Запрошенное количество")
    available: int = Field(description="Доступное количество")
    items: list[B2CInsufficientStockItem] = Field(
        default_factory=list,
        description="Полный список позиций корзины, по которым не хватило остатка",
    )
