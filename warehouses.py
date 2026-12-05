"""
Выжимка логики складов, категорий, товаров, остатков (stocks), транзакций и B2C-резервирования
из ветки `main` (FastAPI + SQLAlchemy + Clean Architecture).

Файл НЕ предназначен для прямого запуска как единый скрипт — это справочный модуль со всеми слоями,
на основе которого можно собрать отдельный микросервис склада с HTTP API.
"""

from __future__ import annotations

import re
import uuid
from abc import ABC, abstractmethod
from dataclasses import dataclass, field
from datetime import UTC, datetime
from decimal import Decimal
from enum import StrEnum
from typing import TYPE_CHECKING, Annotated, Any
from uuid import UUID, uuid4

from fastapi import APIRouter, Depends, HTTPException, Query, status
from pydantic import BaseModel as PydanticBaseModel
from pydantic import Field
from sqlalchemy import (
    Boolean,
    CheckConstraint,
    ForeignKey,
    Index,
    Integer,
    Numeric,
    String,
    select,
    text,
    update,
)
from sqlalchemy import Enum as SQLEnum
from sqlalchemy import delete as sa_delete
from sqlalchemy.dialects.postgresql import UUID as PG_UUID
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import DeclarativeBase, Mapped, joinedload, mapped_column, relationship


# ==============================================================================
# 1. DOMAIN ENUMS & EXCEPTIONS
# ==============================================================================


class StockTransactionType(StrEnum):
    RECEIPT = "receipt"
    RESERVATION = "reservation"
    CANCEL_RESERVATION = "cancel_reservation"
    SALE = "sale"
    WRITEOFF = "writeoff"
    RETURN = "return"
    ADJUSTMENT = "adjustment"


class TransactionActorType(StrEnum):
    EMPLOYEE = "employee"
    CLIENT = "client"
    SYSTEM = "system"


class StockReferenceType(StrEnum):
    ORDER = "order"
    RECEIPT = "receipt"
    TRANSFER = "transfer"
    INVENTORY = "inventory"
    RETURN = "return"
    WRITEOFF = "writeoff"


class DomainError(Exception):
    pass


class WarehouseNotFoundError(DomainError):
    pass


class WarehouseInactiveError(DomainError):
    pass


class ProductNotFoundError(DomainError):
    pass


class ProductInactiveError(DomainError):
    pass


class StockNotFoundError(DomainError):
    pass


class StockAlreadyExistsError(DomainError):
    pass


class InsufficientStockError(DomainError):
    pass


class B2CInsufficientStockError(InsufficientStockError):
    def __init__(
        self,
        message: str,
        sku: str | None = None,
        requested: int | None = None,
        available: int | None = None,
        items: list[dict[str, Any]] | None = None,
    ) -> None:
        super().__init__(message)
        self.message = message
        self.sku = sku
        self.requested = requested
        self.available = available
        self.items = items or []


class InsufficientReservedStockError(DomainError):
    pass


class InsufficientReservationError(DomainError):
    pass


class ReservationNotFoundError(DomainError):
    pass


class InvalidOrderStateError(DomainError):
    pass


ERROR_MAPPING = {
    WarehouseNotFoundError: (404, "Warehouse not found"),
    WarehouseInactiveError: (409, "Warehouse is inactive"),
    ProductNotFoundError: (404, "Product not found"),
    ProductInactiveError: (409, "Product is inactive"),
    StockNotFoundError: (404, "Stock not found"),
    StockAlreadyExistsError: (409, "Stock already exists"),
    InsufficientStockError: (400, "Insufficient stock"),
    InsufficientReservedStockError: (400, "Insufficient reserved stock"),
    InsufficientReservationError: (400, "Insufficient reservation"),
}


# ==============================================================================
# 2. DOMAIN ENTITIES
# ==============================================================================


@dataclass(slots=True)
class Warehouse:
    name: str
    id: UUID = field(default_factory=uuid4)
    address: str | None = None
    is_active: bool = True


@dataclass(slots=True)
class Category:
    name: str
    id: UUID = field(default_factory=uuid4)
    is_active: bool = True


@dataclass(slots=True)
class Product:
    category_id: UUID
    name: str
    price: Decimal
    id: UUID = field(default_factory=uuid4)
    sku: str | None = None
    photo_id: UUID | None = None
    volume: Decimal = field(default=Decimal("0.000"))
    weight: Decimal = field(default=Decimal("0.000"))
    items_in_box: int = 1
    is_active: bool = True


@dataclass(slots=True)
class Stock:
    warehouse_id: UUID
    product_id: UUID
    quantity: int = 0
    reserved_quantity: int = 0
    updated_at: datetime = field(default_factory=lambda: datetime.now(UTC))

    def __post_init__(self) -> None:
        if self.quantity < 0:
            raise ValueError("Quantity cannot be negative")
        if self.reserved_quantity < 0:
            raise ValueError("Reserved quantity cannot be negative")
        if self.reserved_quantity > self.quantity:
            raise ValueError("Reserved quantity cannot exceed quantity")

    @property
    def available_quantity(self) -> int:
        return self.quantity - self.reserved_quantity

    def increase(self, amount: int) -> None:
        if amount <= 0:
            raise ValueError("Amount must be positive")
        self.quantity += amount
        self._touch()

    def reserve(self, amount: int) -> None:
        if amount <= 0:
            raise ValueError("Amount must be positive")
        if self.available_quantity < amount:
            raise InsufficientStockError(
                f"Insufficient stock: available={self.available_quantity}, required={amount}"
            )
        self.reserved_quantity += amount
        self._touch()

    def release_reservation(self, amount: int) -> None:
        if amount <= 0:
            raise ValueError("Amount must be positive")
        if self.reserved_quantity < amount:
            raise InsufficientReservedStockError(
                f"Insufficient reserved stock: reserved={self.reserved_quantity}, requested_release={amount}"
            )
        self.reserved_quantity -= amount
        self._touch()

    def sell(self, amount: int) -> None:
        if amount <= 0:
            raise ValueError("Amount must be positive")
        if self.reserved_quantity < amount:
            raise InsufficientReservationError(
                f"Insufficient reservation for sale: reserved={self.reserved_quantity}, required={amount}"
            )
        self.quantity -= amount
        self.reserved_quantity -= amount
        self._touch()

    def write_off(self, amount: int) -> None:
        if amount <= 0:
            raise ValueError("Amount must be positive")
        if self.available_quantity < amount:
            raise InsufficientStockError(
                f"Insufficient stock for write-off: available={self.available_quantity}, required={amount}"
            )
        self.quantity -= amount
        self._touch()

    def return_product(self, amount: int) -> None:
        if amount <= 0:
            raise ValueError("Amount must be positive")
        self.quantity += amount
        self._touch()

    def adjust(self, new_quantity: int) -> int:
        if new_quantity < 0:
            raise ValueError("Quantity cannot be negative")
        if new_quantity < self.reserved_quantity:
            raise ValueError(
                f"New quantity ({new_quantity}) cannot be less than reserved quantity ({self.reserved_quantity})"
            )
        delta = new_quantity - self.quantity
        self.quantity = new_quantity
        self._touch()
        return delta

    def _touch(self) -> None:
        self.updated_at = datetime.now(UTC)


@dataclass(slots=True)
class StockTransaction:
    warehouse_id: UUID
    product_id: UUID
    quantity_delta: int
    transaction_type: StockTransactionType
    reference_type: StockReferenceType
    reference_id: UUID
    id: UUID = field(default_factory=uuid4)
    actor_type: TransactionActorType = TransactionActorType.SYSTEM
    created_by_id: UUID | None = None
    created_at: datetime = field(default_factory=lambda: datetime.now(UTC))


# ==============================================================================
# 3. DATABASE MODELS (SQLAlchemy / PostgreSQL)
# ==============================================================================


class BaseDBModel(DeclarativeBase):
    pass


class WarehouseModel(BaseDBModel):
    __tablename__ = "warehouses"

    id: Mapped[UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        primary_key=True,
        default=uuid4,
    )
    name: Mapped[str] = mapped_column(
        String(100),
        nullable=False,
        unique=True,
    )
    address: Mapped[str | None] = mapped_column(nullable=True)
    is_active: Mapped[bool] = mapped_column(
        Boolean,
        default=True,
        nullable=False,
    )

    stocks: Mapped[list[StockModel]] = relationship(
        back_populates="warehouse",
        cascade="all, delete-orphan",
    )
    transactions: Mapped[list[StockTransactionModel]] = relationship(
        back_populates="warehouse"
    )


class CategoryModel(BaseDBModel):
    __tablename__ = "categories"

    id: Mapped[UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        primary_key=True,
        default=uuid4,
    )
    name: Mapped[str] = mapped_column(
        String(100),
        nullable=False,
    )
    is_active: Mapped[bool] = mapped_column(
        Boolean,
        default=True,
        nullable=False,
    )

    products: Mapped[list[ProductModel]] = relationship(
        back_populates="category",
    )


class ProductModel(BaseDBModel):
    __tablename__ = "products"

    id: Mapped[UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        primary_key=True,
        default=uuid4,
    )
    category_id: Mapped[UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        ForeignKey("categories.id", ondelete="RESTRICT"),
        nullable=False,
    )
    name: Mapped[str] = mapped_column(
        String(150),
        nullable=False,
    )
    sku: Mapped[str | None] = mapped_column(
        String(64),
        unique=True,
        index=True,
        nullable=True,
    )
    price: Mapped[Decimal] = mapped_column(
        Numeric(15, 2),
        nullable=False,
    )
    photo_id: Mapped[UUID | None] = mapped_column(
        PG_UUID(as_uuid=True),
        # В оригинале: ForeignKey("media_objects.id", ondelete="SET NULL")
        nullable=True,
    )
    volume: Mapped[Decimal] = mapped_column(
        Numeric(10, 3),
        nullable=False,
        default=Decimal("0.000"),
    )
    weight: Mapped[Decimal] = mapped_column(
        Numeric(10, 3),
        nullable=False,
        default=Decimal("0.000"),
    )
    items_in_box: Mapped[int] = mapped_column(
        Integer,
        nullable=False,
        default=1,
    )
    is_active: Mapped[bool] = mapped_column(
        Boolean,
        nullable=False,
        default=True,
    )

    category: Mapped[CategoryModel] = relationship(back_populates="products")
    stocks: Mapped[list[StockModel]] = relationship(
        back_populates="product",
        cascade="all, delete-orphan",
    )
    transactions: Mapped[list[StockTransactionModel]] = relationship(
        back_populates="product"
    )


class StockModel(BaseDBModel):
    __tablename__ = "stocks"

    __table_args__ = (
        CheckConstraint("quantity >= 0", name="ck_stock_quantity_positive"),
        CheckConstraint(
            "reserved_quantity >= 0", name="ck_stock_reserved_quantity_positive"
        ),
        CheckConstraint(
            "reserved_quantity <= quantity", name="ck_stock_reserved_le_quantity"
        ),
    )

    warehouse_id: Mapped[UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        ForeignKey("warehouses.id", ondelete="CASCADE"),
        primary_key=True,
    )
    product_id: Mapped[UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        ForeignKey("products.id", ondelete="CASCADE"),
        primary_key=True,
    )
    quantity: Mapped[int] = mapped_column(
        Integer,
        nullable=False,
        default=0,
    )
    reserved_quantity: Mapped[int] = mapped_column(
        Integer,
        nullable=False,
        default=0,
    )

    warehouse: Mapped[WarehouseModel] = relationship(back_populates="stocks")
    product: Mapped[ProductModel] = relationship(back_populates="stocks")

    @property
    def available_quantity(self) -> int:
        return self.quantity - self.reserved_quantity


class StockTransactionModel(BaseDBModel):
    __tablename__ = "stock_transactions"

    __table_args__ = (
        Index(
            "idx_stock_tx_warehouse_product_created",
            "warehouse_id",
            "product_id",
            "created_at",
        ),
    )

    id: Mapped[uuid.UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        primary_key=True,
        default=uuid.uuid4,
    )
    warehouse_id: Mapped[uuid.UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        ForeignKey("warehouses.id", ondelete="RESTRICT"),
        nullable=False,
    )
    product_id: Mapped[uuid.UUID] = mapped_column(
        PG_UUID(as_uuid=True),
        ForeignKey("products.id", ondelete="RESTRICT"),
        nullable=False,
    )
    quantity_delta: Mapped[int] = mapped_column(Integer, nullable=False)
    transaction_type: Mapped[StockTransactionType] = mapped_column(
        SQLEnum(StockTransactionType, name="stock_transaction_type_enum"),
        nullable=False,
    )
    reference_type: Mapped[str] = mapped_column(String(50), nullable=False)
    reference_id: Mapped[uuid.UUID] = mapped_column(
        PG_UUID(as_uuid=True), nullable=False
    )
    actor_type: Mapped[TransactionActorType] = mapped_column(
        SQLEnum(TransactionActorType, name="transaction_actor_type_enum"),
        nullable=False,
        default=TransactionActorType.SYSTEM,
    )
    created_by_id: Mapped[uuid.UUID | None] = mapped_column(
        PG_UUID(as_uuid=True), nullable=True
    )
    created_at: Mapped[datetime] = mapped_column(
        nullable=False,
        server_default=text("now()"),
    )

    warehouse: Mapped[WarehouseModel] = relationship(back_populates="transactions")
    product: Mapped[ProductModel] = relationship(back_populates="transactions")


# ==============================================================================
# 4. APPLICATION DTOs
# ==============================================================================


@dataclass(slots=True, frozen=True)
class WarehouseCreateDTO:
    name: str
    address: str | None = None


@dataclass(slots=True, frozen=True)
class WarehouseUpdateDTO:
    name: str | None = None
    address: str | None = None
    is_active: bool | None = None


@dataclass(slots=True, frozen=True)
class WarehouseDTO:
    id: UUID
    name: str
    address: str | None = None
    is_active: bool = True


@dataclass(slots=True, frozen=True)
class WarehouseShortDTO:
    id: UUID
    name: str


@dataclass(slots=True, frozen=True)
class CategoryCreateDTO:
    name: str


@dataclass(slots=True, frozen=True)
class CategoryUpdateDTO:
    name: str | None = None
    is_active: bool | None = None


@dataclass(slots=True, frozen=True)
class CategoryDTO:
    id: UUID
    name: str
    is_active: bool = True


@dataclass(slots=True, frozen=True)
class ProductCreateDTO:
    name: str
    price: Decimal
    category_id: UUID
    sku: str | None = None
    photo_id: UUID | None = None
    volume: Decimal = Decimal("0.000")
    weight: Decimal = Decimal("0.000")
    items_in_box: int = 1


@dataclass(slots=True, frozen=True)
class ProductUpdateDTO:
    name: str | None = None
    sku: str | None = None
    price: Decimal | None = None
    category_id: UUID | None = None
    photo_id: UUID | None = None
    volume: Decimal | None = None
    weight: Decimal | None = None
    items_in_box: int | None = None
    is_active: bool | None = None


@dataclass(slots=True, frozen=True)
class ProductDTO:
    id: UUID
    name: str
    price: Decimal
    category_id: UUID
    sku: str | None = None
    photo_id: UUID | None = None
    volume: Decimal = Decimal("0.000")
    weight: Decimal = Decimal("0.000")
    items_in_box: int = 1
    photo_url: str | None = None
    is_active: bool = True


@dataclass(slots=True, frozen=True)
class StockCreateDTO:
    warehouse_id: UUID
    product_id: UUID


@dataclass(slots=True, frozen=True)
class StockOperationDTO:
    warehouse_id: UUID
    product_id: UUID
    quantity: int
    actor_type: TransactionActorType = TransactionActorType.EMPLOYEE
    reference_type: StockReferenceType = StockReferenceType.RECEIPT
    reference_id: UUID | None = None
    created_by_id: UUID | None = None


@dataclass(slots=True, frozen=True)
class StockBatchItemDTO:
    product_id: UUID
    quantity: int


@dataclass(slots=True, frozen=True)
class StockBatchOperationDTO:
    warehouse_id: UUID
    items: list[StockBatchItemDTO]
    actor_type: TransactionActorType
    reference_type: StockReferenceType
    reference_id: UUID
    created_by_id: UUID | None = None


@dataclass(slots=True, frozen=True)
class StockAdjustDTO:
    warehouse_id: UUID
    product_id: UUID
    new_quantity: int
    reference_id: UUID | None = None


@dataclass(slots=True, frozen=True)
class StockSummaryDTO:
    warehouse: WarehouseShortDTO
    quantity: int
    reserved_quantity: int
    available_quantity: int
    updated_at: datetime | None = None


@dataclass(slots=True, frozen=True)
class ProductWithStockDTO:
    id: UUID
    name: str
    price: Decimal
    volume: Decimal
    weight: Decimal
    items_in_box: int
    category: CategoryDTO
    sku: str | None = None
    photo_id: UUID | None = None
    photo_url: str | None = None
    stock: StockSummaryDTO | None = None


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


# ==============================================================================
# 5. REPOSITORY & SERVICE INTERFACES (ABCs) + UoW
# ==============================================================================


class IWarehouseRepository(ABC):
    @abstractmethod
    async def add(self, warehouse: Warehouse) -> None: ...

    @abstractmethod
    async def get_by_id(self, warehouse_id: UUID) -> Warehouse | None: ...

    @abstractmethod
    async def exists_by(self, **kwargs) -> bool: ...

    @abstractmethod
    async def list(self, is_active: bool = True) -> list[Warehouse]: ...

    @abstractmethod
    async def list_all(self, only_active: bool = True) -> list[Warehouse]: ...

    @abstractmethod
    async def update(self, warehouse: Warehouse) -> None: ...

    @abstractmethod
    async def delete(self, warehouse: Warehouse) -> None: ...


class ICategoryRepository(ABC):
    @abstractmethod
    async def add(self, category: Category) -> None: ...

    @abstractmethod
    async def get_by_id(self, category_id: UUID) -> Category | None: ...

    @abstractmethod
    async def exists_by(self, **kwargs) -> bool: ...

    @abstractmethod
    async def list_all(self, only_active: bool = True) -> list[Category]: ...

    @abstractmethod
    async def update(self, category: Category) -> None: ...

    @abstractmethod
    async def delete(self, category: Category) -> None: ...


class IProductRepository(ABC):
    @abstractmethod
    async def add(self, product: Product) -> None: ...

    @abstractmethod
    async def get_by_id(self, product_id: UUID) -> Product | None: ...

    @abstractmethod
    async def get_by_sku(self, sku: str) -> Product | None: ...

    @abstractmethod
    async def list_by_skus(self, skus: list[str]) -> list[Product]: ...

    @abstractmethod
    async def exists_by(self, **kwargs) -> bool: ...

    @abstractmethod
    async def list_by_ids(self, product_ids: list[UUID]) -> list[Product]: ...

    @abstractmethod
    async def list_all(self, only_active: bool = True) -> list[Product]: ...

    @abstractmethod
    async def update(self, product: Product) -> None: ...

    @abstractmethod
    async def delete(self, product: Product) -> None: ...


class IStockRepository(ABC):
    @abstractmethod
    async def add(self, stock: Stock) -> None: ...

    @abstractmethod
    async def get(self, warehouse_id: UUID, product_id: UUID) -> Stock | None: ...

    @abstractmethod
    async def get_for_update(
        self, warehouse_id: UUID, product_id: UUID
    ) -> Stock | None: ...

    @abstractmethod
    async def get_many_for_update(
        self, warehouse_id: UUID, product_ids: list[UUID]
    ) -> list[Stock]: ...

    @abstractmethod
    async def exists_by(self, **kwargs) -> bool: ...

    @abstractmethod
    async def list_by_warehouse(self, warehouse_id: UUID) -> list[Stock]: ...

    @abstractmethod
    async def list_by_warehouse_and_products(
        self, warehouse_id: UUID, product_ids: list[UUID]
    ) -> list[Stock]: ...

    @abstractmethod
    async def get_stocks_by_warehouse(
        self, warehouse_id: UUID
    ) -> list[ProductWithStockDTO]: ...

    @abstractmethod
    async def update(self, stock: Stock) -> None: ...

    @abstractmethod
    async def delete(self, stock: Stock) -> None: ...


class IStockTransactionRepository(ABC):
    @abstractmethod
    async def add(self, transaction: StockTransaction) -> None: ...

    @abstractmethod
    async def acquire_reference_lock(self, reference_id: UUID) -> None: ...

    @abstractmethod
    async def list_by_reference(self, reference_id: UUID) -> list[StockTransaction]: ...

    @abstractmethod
    async def list_by_product(self, product_id: UUID) -> list[StockTransaction]: ...

    @abstractmethod
    async def list_by_warehouse(self, warehouse_id: UUID) -> list[StockTransaction]: ...

    @abstractmethod
    async def list_all(self) -> list[StockTransaction]: ...


class IUnitOfWork(ABC):
    warehouses: IWarehouseRepository
    categories: ICategoryRepository
    products: IProductRepository
    stocks: IStockRepository
    stock_transactions: IStockTransactionRepository

    @abstractmethod
    async def commit(self) -> None: ...

    @abstractmethod
    async def rollback(self) -> None: ...


# ==============================================================================
# 6. POSTGRES REPOSITORIES (SQLAlchemy AsyncSession)
# ==============================================================================


class PostgresWarehousesRepository(IWarehouseRepository):
    def __init__(self, session: AsyncSession) -> None:
        self._session = session

    async def add(self, warehouse: Warehouse) -> None:
        model = self._to_model(warehouse)
        self._session.add(model)
        await self._session.flush()

    async def get_by_id(self, warehouse_id: UUID) -> Warehouse | None:
        result = await self._session.execute(
            select(WarehouseModel).where(WarehouseModel.id == warehouse_id)
        )
        model = result.scalar_one_or_none()
        return self._to_domain(model) if model else None

    async def exists_by(self, **kwargs) -> bool:
        stmt = select(select(WarehouseModel).filter_by(**kwargs).exists())
        result = await self._session.execute(stmt)
        return bool(result.scalar())

    async def list(self, is_active: bool = True) -> list[Warehouse]:
        stmt = select(WarehouseModel).where(WarehouseModel.is_active.is_(is_active))
        result = await self._session.execute(stmt)
        return [self._to_domain(m) for m in result.scalars().all()]

    async def list_all(self, only_active: bool = True) -> list[Warehouse]:
        stmt = select(WarehouseModel)
        if only_active:
            stmt = stmt.where(WarehouseModel.is_active.is_(True))
        result = await self._session.execute(stmt)
        return [self._to_domain(m) for m in result.scalars().all()]

    async def update(self, warehouse: Warehouse) -> None:
        await self._session.execute(
            update(WarehouseModel)
            .where(WarehouseModel.id == warehouse.id)
            .values(
                name=warehouse.name,
                address=warehouse.address,
                is_active=warehouse.is_active,
            )
        )
        await self._session.flush()

    async def delete(self, warehouse: Warehouse) -> None:
        await self._session.execute(
            sa_delete(WarehouseModel).where(WarehouseModel.id == warehouse.id)
        )
        await self._session.flush()

    def _to_domain(self, model: WarehouseModel) -> Warehouse:
        return Warehouse(
            id=model.id,
            name=model.name,
            address=model.address,
            is_active=model.is_active,
        )

    def _to_model(self, warehouse: Warehouse) -> WarehouseModel:
        return WarehouseModel(
            id=warehouse.id,
            name=warehouse.name,
            address=warehouse.address,
            is_active=warehouse.is_active,
        )


class PostgresCategoriesRepository(ICategoryRepository):
    def __init__(self, session: AsyncSession) -> None:
        self._session = session

    async def add(self, category: Category) -> None:
        model = self._to_model(category)
        self._session.add(model)
        await self._session.flush()

    async def get_by_id(self, category_id: UUID) -> Category | None:
        result = await self._session.execute(
            select(CategoryModel).where(CategoryModel.id == category_id)
        )
        model = result.scalar_one_or_none()
        return self._to_domain(model) if model else None

    async def exists_by(self, **kwargs) -> bool:
        stmt = select(select(CategoryModel).filter_by(**kwargs).exists())
        result = await self._session.execute(stmt)
        return bool(result.scalar())

    async def list_all(self, only_active: bool = True) -> list[Category]:
        stmt = select(CategoryModel)
        if only_active:
            stmt = stmt.where(CategoryModel.is_active.is_(True))
        result = await self._session.execute(stmt)
        return [self._to_domain(m) for m in result.scalars().all()]

    async def update(self, category: Category) -> None:
        await self._session.execute(
            update(CategoryModel)
            .where(CategoryModel.id == category.id)
            .values(name=category.name, is_active=category.is_active)
        )
        await self._session.flush()

    async def delete(self, category: Category) -> None:
        await self._session.execute(
            sa_delete(CategoryModel).where(CategoryModel.id == category.id)
        )
        await self._session.flush()

    def _to_domain(self, model: CategoryModel) -> Category:
        return Category(
            id=model.id,
            name=model.name,
            is_active=model.is_active,
        )

    def _to_model(self, category: Category) -> CategoryModel:
        return CategoryModel(
            id=category.id,
            name=category.name,
            is_active=category.is_active,
        )


class PostgresProductsRepository(IProductRepository):
    def __init__(self, session: AsyncSession) -> None:
        self._session = session

    async def add(self, product: Product) -> None:
        model = self._to_model(product)
        self._session.add(model)
        await self._session.flush()

    async def get_by_id(self, product_id: UUID) -> Product | None:
        result = await self._session.execute(
            select(ProductModel).where(ProductModel.id == product_id)
        )
        model = result.scalar_one_or_none()
        return self._to_domain(model) if model else None

    async def get_by_sku(self, sku: str) -> Product | None:
        result = await self._session.execute(
            select(ProductModel).where(ProductModel.sku == sku)
        )
        model = result.scalar_one_or_none()
        return self._to_domain(model) if model else None

    async def list_by_skus(self, skus: list[str]) -> list[Product]:
        if not skus:
            return []
        stmt = select(ProductModel).where(ProductModel.sku.in_(skus))
        result = (await self._session.execute(stmt)).scalars().all()
        return [self._to_domain(model) for model in result]

    async def exists_by(self, **kwargs) -> bool:
        stmt = select(select(ProductModel).filter_by(**kwargs).exists())
        result = await self._session.execute(stmt)
        return bool(result.scalar())

    async def list_by_ids(self, product_ids: list[UUID]) -> list[Product]:
        if not product_ids:
            return []
        stmt = select(ProductModel).where(ProductModel.id.in_(product_ids))
        result = (await self._session.execute(stmt)).scalars().all()
        return [self._to_domain(model) for model in result]

    async def list_all(self, only_active: bool = True) -> list[Product]:
        stmt = select(ProductModel)
        if only_active:
            stmt = stmt.where(ProductModel.is_active.is_(True))
        result = await self._session.execute(stmt)
        return [self._to_domain(m) for m in result.scalars().all()]

    async def update(self, product: Product) -> None:
        await self._session.execute(
            update(ProductModel)
            .where(ProductModel.id == product.id)
            .values(
                category_id=product.category_id,
                name=product.name,
                sku=product.sku,
                price=product.price,
                photo_id=product.photo_id,
                volume=product.volume,
                weight=product.weight,
                items_in_box=product.items_in_box,
                is_active=product.is_active,
            )
        )
        await self._session.flush()

    async def delete(self, product: Product) -> None:
        await self._session.execute(
            sa_delete(ProductModel).where(ProductModel.id == product.id)
        )
        await self._session.flush()

    def _to_domain(self, model: ProductModel) -> Product:
        return Product(
            id=model.id,
            category_id=model.category_id,
            name=model.name,
            sku=model.sku,
            price=model.price,
            photo_id=model.photo_id,
            volume=model.volume,
            weight=model.weight,
            items_in_box=model.items_in_box,
            is_active=model.is_active,
        )

    def _to_model(self, product: Product) -> ProductModel:
        return ProductModel(
            id=product.id,
            category_id=product.category_id,
            name=product.name,
            sku=product.sku,
            price=product.price,
            photo_id=product.photo_id,
            volume=product.volume,
            weight=product.weight,
            items_in_box=product.items_in_box,
            is_active=product.is_active,
        )


class PostgresStocksRepository(IStockRepository):
    def __init__(self, session: AsyncSession) -> None:
        self._session = session

    async def add(self, stock: Stock) -> None:
        model = self._to_model(stock)
        self._session.add(model)
        await self._session.flush()

    async def get(self, warehouse_id: UUID, product_id: UUID) -> Stock | None:
        result = await self._session.execute(
            select(StockModel).where(
                StockModel.warehouse_id == warehouse_id,
                StockModel.product_id == product_id,
            )
        )
        model = result.scalar_one_or_none()
        return self._to_domain(model) if model else None

    async def get_for_update(
        self, warehouse_id: UUID, product_id: UUID
    ) -> Stock | None:
        result = await self._session.execute(
            select(StockModel)
            .where(
                StockModel.warehouse_id == warehouse_id,
                StockModel.product_id == product_id,
            )
            .with_for_update()
        )
        model = result.scalar_one_or_none()
        return self._to_domain(model) if model else None

    async def get_many_for_update(
        self,
        warehouse_id: UUID,
        product_ids: list[UUID],
    ) -> list[Stock]:
        result = await self._session.execute(
            select(StockModel)
            .where(
                StockModel.warehouse_id == warehouse_id,
                StockModel.product_id.in_(product_ids),
            )
            .order_by(StockModel.product_id)
            .with_for_update()
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    async def exists_by(self, **kwargs) -> bool:
        stmt = select(select(StockModel).filter_by(**kwargs).exists())
        result = await self._session.execute(stmt)
        return bool(result.scalar())

    async def list_by_warehouse(self, warehouse_id: UUID) -> list[Stock]:
        result = await self._session.execute(
            select(StockModel).where(StockModel.warehouse_id == warehouse_id)
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    async def list_by_warehouse_and_products(
        self, warehouse_id: UUID, product_ids: list[UUID]
    ) -> list[Stock]:
        if not product_ids:
            return []
        result = await self._session.execute(
            select(StockModel).where(
                StockModel.warehouse_id == warehouse_id,
                StockModel.product_id.in_(product_ids),
            )
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    async def get_stocks_by_warehouse(
        self, warehouse_id: UUID
    ) -> list[ProductWithStockDTO]:
        stmt = (
            select(StockModel)
            .where(StockModel.warehouse_id == warehouse_id)
            .options(
                joinedload(StockModel.warehouse),
                joinedload(StockModel.product).joinedload(ProductModel.category),
            )
        )
        result = await self._session.execute(stmt)
        models = result.scalars().all()
        inventory: list[ProductWithStockDTO] = []
        for stock in models:
            category_dto = CategoryDTO(
                id=stock.product.category.id,
                name=stock.product.category.name,
                is_active=stock.product.category.is_active,
            )
            stock_summary_dto = StockSummaryDTO(
                warehouse=WarehouseShortDTO(
                    id=stock.warehouse.id,
                    name=stock.warehouse.name,
                ),
                quantity=stock.quantity,
                reserved_quantity=stock.reserved_quantity,
                available_quantity=stock.quantity - stock.reserved_quantity,
                updated_at=getattr(stock, "updated_at", None),
            )
            product_dto = ProductWithStockDTO(
                id=stock.product.id,
                name=stock.product.name,
                sku=getattr(stock.product, "sku", None),
                price=stock.product.price,
                volume=stock.product.volume,
                weight=stock.product.weight,
                items_in_box=stock.product.items_in_box,
                category=category_dto,
                photo_id=stock.product.photo_id,
                photo_url=getattr(stock.product, "photo_url", None),
                stock=stock_summary_dto,
            )
            inventory.append(product_dto)
        return inventory

    async def update(self, stock: Stock) -> None:
        await self._session.execute(
            update(StockModel)
            .where(
                StockModel.warehouse_id == stock.warehouse_id,
                StockModel.product_id == stock.product_id,
            )
            .values(
                quantity=stock.quantity,
                reserved_quantity=stock.reserved_quantity,
            )
        )
        await self._session.flush()

    async def delete(self, stock: Stock) -> None:
        await self._session.execute(
            sa_delete(StockModel).where(
                StockModel.warehouse_id == stock.warehouse_id,
                StockModel.product_id == stock.product_id,
            )
        )
        await self._session.flush()

    def _to_domain(self, model: StockModel) -> Stock:
        return Stock(
            warehouse_id=model.warehouse_id,
            product_id=model.product_id,
            quantity=model.quantity,
            reserved_quantity=model.reserved_quantity,
        )

    def _to_model(self, stock: Stock) -> StockModel:
        return StockModel(
            warehouse_id=stock.warehouse_id,
            product_id=stock.product_id,
            quantity=stock.quantity,
            reserved_quantity=stock.reserved_quantity,
        )


class PostgresStockTransactionRepository(IStockTransactionRepository):
    def __init__(self, session: AsyncSession) -> None:
        self._session = session

    async def add(self, transaction: StockTransaction) -> None:
        model = self._to_model(transaction)
        self._session.add(model)
        await self._session.flush()

    async def acquire_reference_lock(self, reference_id: UUID) -> None:
        bind = self._session.bind
        if bind is not None and bind.dialect.name == "postgresql":
            # Map 128-bit UUID to a signed 64-bit integer for pg_advisory_xact_lock
            lock_id = int.from_bytes(
                reference_id.bytes[:8], byteorder="big", signed=True
            )
            await self._session.execute(
                text("SELECT pg_advisory_xact_lock(:lock_id)"),
                {"lock_id": lock_id},
            )

    async def list_by_reference(self, reference_id: UUID) -> list[StockTransaction]:
        result = await self._session.execute(
            select(StockTransactionModel).where(
                StockTransactionModel.reference_id == reference_id
            )
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    async def list_by_product(self, product_id: UUID) -> list[StockTransaction]:
        result = await self._session.execute(
            select(StockTransactionModel).where(
                StockTransactionModel.product_id == product_id
            )
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    async def list_by_warehouse(self, warehouse_id: UUID) -> list[StockTransaction]:
        result = await self._session.execute(
            select(StockTransactionModel)
            .where(StockTransactionModel.warehouse_id == warehouse_id)
            .order_by(StockTransactionModel.created_at.desc())
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    async def list_all(self) -> list[StockTransaction]:
        result = await self._session.execute(
            select(StockTransactionModel).order_by(
                StockTransactionModel.created_at.desc()
            )
        )
        return [self._to_domain(m) for m in result.scalars().all()]

    def _to_domain(self, model: StockTransactionModel) -> StockTransaction:
        return StockTransaction(
            id=model.id,
            warehouse_id=model.warehouse_id,
            product_id=model.product_id,
            quantity_delta=model.quantity_delta,
            transaction_type=model.transaction_type,
            reference_type=model.reference_type,  # type: ignore[arg-type]
            reference_id=model.reference_id,
            actor_type=model.actor_type,
            created_by_id=model.created_by_id,
            created_at=model.created_at,
        )

    def _to_model(self, transaction: StockTransaction) -> StockTransactionModel:
        return StockTransactionModel(
            id=transaction.id,
            warehouse_id=transaction.warehouse_id,
            product_id=transaction.product_id,
            quantity_delta=transaction.quantity_delta,
            transaction_type=transaction.transaction_type,
            reference_type=transaction.reference_type,
            reference_id=transaction.reference_id,
            actor_type=transaction.actor_type,
            created_by_id=transaction.created_by_id,
        )


# ==============================================================================
# 7. APPLICATION SERVICES
# ==============================================================================


class WarehousesService:
    def __init__(self, uow: IUnitOfWork) -> None:
        self._uow = uow

    async def create_warehouse(self, dto: WarehouseCreateDTO) -> Warehouse:
        if await self._uow.warehouses.exists_by(name=dto.name):
            raise ValueError(f"Warehouse name {dto.name} already exists")

        warehouse = Warehouse(name=dto.name, address=dto.address)
        await self._uow.warehouses.add(warehouse)
        await self._uow.commit()
        return warehouse

    async def get_by_id(self, warehouse_id: UUID) -> Warehouse | None:
        return await self._uow.warehouses.get_by_id(warehouse_id)

    async def list(self, is_active: bool = True) -> list[Warehouse]:
        return await self._uow.warehouses.list(is_active=is_active)

    async def get_all_warehouses(self, only_active: bool = True) -> list[Warehouse]:
        return await self._uow.warehouses.list_all(only_active=only_active)

    async def update_warehouse(
        self, warehouse_id: UUID, dto: WarehouseUpdateDTO
    ) -> Warehouse:
        warehouse = await self._uow.warehouses.get_by_id(warehouse_id)
        if not warehouse:
            raise ValueError(f"Warehouse {warehouse_id} not found")

        if dto.name is not None:
            warehouse.name = dto.name
        if dto.address is not None:
            warehouse.address = dto.address
        if dto.is_active is not None:
            warehouse.is_active = bool(dto.is_active)

        await self._uow.warehouses.update(warehouse)
        await self._uow.commit()
        return warehouse


class CategoriesService:
    def __init__(self, uow: IUnitOfWork) -> None:
        self._uow = uow

    async def create_category(self, dto: CategoryCreateDTO) -> Category:
        if await self._uow.categories.exists_by(name=dto.name):
            raise ValueError(f"Category name '{dto.name}' already exists")

        category = Category(name=dto.name)
        await self._uow.categories.add(category)
        await self._uow.commit()
        return category

    async def get_by_id(self, category_id: UUID) -> Category | None:
        return await self._uow.categories.get_by_id(category_id)

    async def get_all_categories(self, only_active: bool = True) -> list[Category]:
        return await self._uow.categories.list_all(only_active)

    async def update_category(
        self, category_id: UUID, dto: CategoryUpdateDTO
    ) -> Category:
        category = await self._uow.categories.get_by_id(category_id)
        if not category:
            raise ValueError(f"Category {category_id} not found")

        if dto.name is not None:
            category.name = dto.name
        if dto.is_active is not None:
            category.is_active = bool(dto.is_active)

        await self._uow.categories.update(category)
        await self._uow.commit()
        return category

    async def delete_category(self, category_id: UUID) -> None:
        category = await self._uow.categories.get_by_id(category_id)
        if not category:
            raise ValueError(f"Category {category_id} not found")

        await self._uow.categories.delete(category)
        await self._uow.commit()


class ProductsService:
    def __init__(self, uow: IUnitOfWork) -> None:
        self._uow = uow

    async def create_product(self, dto: ProductCreateDTO) -> Product:
        category = await self._uow.categories.get_by_id(dto.category_id)
        if not category:
            raise ValueError(f"Category with ID {dto.category_id} not found")
        if not category.is_active:
            raise ValueError("You cannot add a product to an inactive category.")
        if await self._uow.products.exists_by(name=dto.name):
            raise ValueError(f"A product named '{dto.name}' already exists")
        if dto.sku and await self._uow.products.exists_by(sku=dto.sku):
            raise ValueError(f"A product with SKU '{dto.sku}' already exists")

        product = Product(
            name=dto.name,
            sku=dto.sku,
            price=dto.price,
            category_id=dto.category_id,
            photo_id=dto.photo_id,
            volume=dto.volume,
            weight=dto.weight,
            items_in_box=dto.items_in_box,
        )
        await self._uow.products.add(product)
        await self._uow.commit()
        return product

    async def get_by_id(self, product_id: UUID) -> Product | None:
        return await self._uow.products.get_by_id(product_id)

    async def get_by_sku(self, sku: str) -> Product | None:
        return await self._uow.products.get_by_sku(sku)

    async def get_all_products(self, only_active: bool = True) -> list[Product]:
        return await self._uow.products.list_all(only_active)

    async def update_product(self, product_id: UUID, dto: ProductUpdateDTO) -> Product:
        product = await self._uow.products.get_by_id(product_id)
        if not product:
            raise ValueError(f"Product {product_id} not found")

        if dto.category_id is not None:
            category = await self._uow.categories.get_by_id(dto.category_id)
            if not category:
                raise ValueError(f"Category with ID {dto.category_id} not found")
            if not category.is_active:
                raise ValueError("You cannot assign a product to an inactive category.")
            product.category_id = dto.category_id

        if dto.name is not None:
            product.name = dto.name
        if dto.sku is not None:
            if dto.sku:
                existing = await self._uow.products.get_by_sku(dto.sku)
                if existing and existing.id != product_id:
                    raise ValueError(f"A product with SKU '{dto.sku}' already exists")
            product.sku = dto.sku
        if dto.price is not None:
            product.price = dto.price
        if dto.photo_id is not None:
            product.photo_id = dto.photo_id
        if dto.volume is not None:
            product.volume = dto.volume
        if dto.weight is not None:
            product.weight = dto.weight
        if dto.items_in_box is not None:
            product.items_in_box = dto.items_in_box
        if dto.is_active is not None:
            product.is_active = bool(dto.is_active)

        await self._uow.products.update(product)
        await self._uow.commit()
        return product

    async def delete_product(self, product_id: UUID) -> None:
        product = await self._uow.products.get_by_id(product_id)
        if not product:
            raise ValueError(f"Product {product_id} not found")

        await self._uow.products.delete(product)
        await self._uow.commit()


class StockService:
    def __init__(self, uow: IUnitOfWork) -> None:
        self._uow = uow

    async def _validate(self, warehouse_id: UUID, product_id: UUID) -> None:
        warehouse = await self._uow.warehouses.get_by_id(warehouse_id)
        if warehouse is None:
            raise WarehouseNotFoundError(f"Warehouse with ID {warehouse_id} not found")
        if not warehouse.is_active:
            raise WarehouseInactiveError("Warehouse is inactive")

        product = await self._uow.products.get_by_id(product_id)
        if product is None:
            raise ProductNotFoundError(f"Product with ID {product_id} not found")
        if not product.is_active:
            raise ProductInactiveError("Product is inactive")

    async def _get_stock_for_update(
        self, warehouse_id: UUID, product_id: UUID
    ) -> Stock:
        stock = await self._uow.stocks.get_for_update(warehouse_id, product_id)
        if stock is None:
            raise StockNotFoundError(
                f"Stock for warehouse {warehouse_id} and product {product_id} not found"
            )
        return stock

    async def _create_transaction(
        self,
        *,
        stock: Stock,
        quantity_delta: int,
        transaction_type: StockTransactionType,
        actor_type: TransactionActorType,
        created_by_id: UUID | None,
        reference_type: StockReferenceType,
        reference_id: UUID | None,
    ) -> None:
        transaction = StockTransaction(
            warehouse_id=stock.warehouse_id,
            product_id=stock.product_id,
            quantity_delta=quantity_delta,
            transaction_type=transaction_type,
            actor_type=actor_type,
            created_by_id=created_by_id,
            reference_type=reference_type,
            reference_id=reference_id or uuid4(),
        )
        await self._uow.stock_transactions.add(transaction)

    async def create_stock(self, dto: StockCreateDTO) -> Stock:
        await self._validate(dto.warehouse_id, dto.product_id)
        exists = await self._uow.stocks.get(dto.warehouse_id, dto.product_id)
        if exists:
            raise StockAlreadyExistsError("Stock already exists")

        stock = Stock(warehouse_id=dto.warehouse_id, product_id=dto.product_id)
        await self._uow.stocks.add(stock)
        await self._uow.commit()
        return stock

    async def add_stock(self, dto: StockOperationDTO) -> Stock:
        await self._validate(dto.warehouse_id, dto.product_id)
        stock = await self._get_stock_for_update(dto.warehouse_id, dto.product_id)
        stock.increase(dto.quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=dto.quantity,
            transaction_type=StockTransactionType.RECEIPT,
            actor_type=dto.actor_type,
            created_by_id=dto.created_by_id,
            reference_type=dto.reference_type,
            reference_id=dto.reference_id,
        )
        await self._uow.commit()
        return stock

    async def reserve_stock(self, dto: StockOperationDTO) -> Stock:
        stock = await self._get_stock_for_update(dto.warehouse_id, dto.product_id)
        stock.reserve(dto.quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=0,
            transaction_type=StockTransactionType.RESERVATION,
            actor_type=dto.actor_type,
            created_by_id=dto.created_by_id,
            reference_type=dto.reference_type,
            reference_id=dto.reference_id,
        )
        return stock

    async def reserve_stocks_batch(self, dto: StockBatchOperationDTO) -> list[Stock]:
        if not dto.items:
            return []

        product_ids = [item.product_id for item in dto.items]
        stocks = await self._uow.stocks.get_many_for_update(
            dto.warehouse_id, product_ids
        )
        stock_map = {s.product_id: s for s in stocks}

        updated_stocks: list[Stock] = []
        for item in dto.items:
            stock = stock_map.get(item.product_id)
            if stock is None:
                raise StockNotFoundError(
                    f"Stock for warehouse {dto.warehouse_id} and product {item.product_id} not found"
                )
            stock.reserve(item.quantity)
            await self._uow.stocks.update(stock)
            await self._create_transaction(
                stock=stock,
                quantity_delta=0,
                transaction_type=StockTransactionType.RESERVATION,
                actor_type=dto.actor_type,
                created_by_id=dto.created_by_id,
                reference_type=dto.reference_type,
                reference_id=dto.reference_id,
            )
            updated_stocks.append(stock)
        return updated_stocks

    async def release_reservation(self, dto: StockOperationDTO) -> Stock:
        stock = await self._get_stock_for_update(dto.warehouse_id, dto.product_id)
        stock.release_reservation(dto.quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=0,
            transaction_type=StockTransactionType.CANCEL_RESERVATION,
            actor_type=dto.actor_type,
            created_by_id=dto.created_by_id,
            reference_type=dto.reference_type,
            reference_id=dto.reference_id,
        )
        return stock

    async def release_reservations_batch(
        self, dto: StockBatchOperationDTO
    ) -> list[Stock]:
        if not dto.items:
            return []

        product_ids = [item.product_id for item in dto.items]
        stocks = await self._uow.stocks.get_many_for_update(
            dto.warehouse_id, product_ids
        )
        stock_map = {s.product_id: s for s in stocks}

        updated_stocks: list[Stock] = []
        for item in dto.items:
            stock = stock_map.get(item.product_id)
            if stock is None:
                raise StockNotFoundError(
                    f"Stock for warehouse {dto.warehouse_id} and product {item.product_id} not found"
                )
            stock.release_reservation(item.quantity)
            await self._uow.stocks.update(stock)
            await self._create_transaction(
                stock=stock,
                quantity_delta=0,
                transaction_type=StockTransactionType.CANCEL_RESERVATION,
                actor_type=dto.actor_type,
                created_by_id=dto.created_by_id,
                reference_type=dto.reference_type,
                reference_id=dto.reference_id,
            )
            updated_stocks.append(stock)
        return updated_stocks

    async def confirm_sale(self, dto: StockOperationDTO) -> Stock:
        stock = await self._get_stock_for_update(dto.warehouse_id, dto.product_id)
        stock.sell(dto.quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=-dto.quantity,
            transaction_type=StockTransactionType.SALE,
            actor_type=dto.actor_type,
            created_by_id=dto.created_by_id,
            reference_type=dto.reference_type,
            reference_id=dto.reference_id,
        )
        return stock

    async def confirm_sales_batch(self, dto: StockBatchOperationDTO) -> list[Stock]:
        if not dto.items:
            return []

        product_ids = [item.product_id for item in dto.items]
        stocks = await self._uow.stocks.get_many_for_update(
            dto.warehouse_id, product_ids
        )
        stock_map = {s.product_id: s for s in stocks}

        updated_stocks: list[Stock] = []
        for item in dto.items:
            stock = stock_map.get(item.product_id)
            if stock is None:
                raise StockNotFoundError(
                    f"Stock for warehouse {dto.warehouse_id} and product {item.product_id} not found"
                )
            stock.sell(item.quantity)
            await self._uow.stocks.update(stock)
            await self._create_transaction(
                stock=stock,
                quantity_delta=-item.quantity,
                transaction_type=StockTransactionType.SALE,
                actor_type=dto.actor_type,
                created_by_id=dto.created_by_id,
                reference_type=dto.reference_type,
                reference_id=dto.reference_id,
            )
            updated_stocks.append(stock)
        return updated_stocks

    async def write_off(self, dto: StockOperationDTO) -> Stock:
        stock = await self._get_stock_for_update(dto.warehouse_id, dto.product_id)
        stock.write_off(dto.quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=-dto.quantity,
            transaction_type=StockTransactionType.WRITEOFF,
            actor_type=dto.actor_type,
            created_by_id=dto.created_by_id,
            reference_type=dto.reference_type,
            reference_id=dto.reference_id,
        )
        await self._uow.commit()
        return stock

    async def return_stock(self, dto: StockOperationDTO) -> Stock:
        stock = await self._get_stock_for_update(dto.warehouse_id, dto.product_id)
        stock.return_product(dto.quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=dto.quantity,
            transaction_type=StockTransactionType.RETURN,
            actor_type=dto.actor_type,
            created_by_id=dto.created_by_id,
            reference_type=dto.reference_type,
            reference_id=dto.reference_id,
        )
        await self._uow.commit()
        return stock

    async def list_transactions(
        self,
        warehouse_id: UUID | None = None,
        product_id: UUID | None = None,
        reference_id: UUID | None = None,
    ) -> list[StockTransaction]:
        if reference_id is not None:
            return await self._uow.stock_transactions.list_by_reference(reference_id)
        if product_id is not None:
            return await self._uow.stock_transactions.list_by_product(product_id)
        if warehouse_id is not None:
            return await self._uow.stock_transactions.list_by_warehouse(warehouse_id)
        return await self._uow.stock_transactions.list_all()

    async def adjust_stock(
        self,
        warehouse_id: UUID,
        product_id: UUID,
        new_quantity: int,
        actor_id: UUID | None = None,
        reference_id: UUID | None = None,
    ) -> Stock:
        await self._validate(warehouse_id, product_id)
        stock = await self._get_stock_for_update(warehouse_id, product_id)
        delta = stock.adjust(new_quantity)

        await self._uow.stocks.update(stock)
        await self._create_transaction(
            stock=stock,
            quantity_delta=delta,
            transaction_type=StockTransactionType.ADJUSTMENT,
            actor_type=TransactionActorType.EMPLOYEE,
            created_by_id=actor_id,
            reference_type=StockReferenceType.INVENTORY,
            reference_id=reference_id,
        )
        await self._uow.commit()
        return stock

    async def get_warehouse_inventory(
        self, warehouse_id: UUID
    ) -> list[ProductWithStockDTO]:
        return await self._uow.stocks.get_stocks_by_warehouse(warehouse_id)


class B2CStockService:
    """
    Идемпотентный сервис интеграции для внешних систем (например, Django B2C).
    Использует advisory-lock по reference_id (UUID заказа) и транзакционные блокировки SELECT ... FOR UPDATE.
    """

    def __init__(self, uow: IUnitOfWork, stocks: StockService) -> None:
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
            in (StockTransactionType.CANCEL_RESERVATION, StockTransactionType.SALE)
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
            except (RuntimeError, ValueError, TypeError):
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

        operation_dto = StockBatchOperationDTO(
            warehouse_id=dto.warehouse_id,
            items=[
                StockBatchItemDTO(
                    product_id=sku_to_product[item.sku].id,
                    quantity=item.quantity,
                )
                for item in dto.items
            ],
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

        operation_dto = StockBatchOperationDTO(
            warehouse_id=dto.warehouse_id,
            items=[
                StockBatchItemDTO(
                    product_id=sku_to_product[item.sku].id,
                    quantity=item.quantity,
                )
                for item in dto.items
            ],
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


# ==============================================================================
# 8. API SCHEMAS (Pydantic HTTP Contracts)
# ==============================================================================


class WarehouseShortResponse(PydanticBaseModel):
    id: UUID
    name: str
    model_config = {"from_attributes": True}


class CategoryResponse(PydanticBaseModel):
    id: UUID
    name: str
    is_active: bool
    model_config = {"from_attributes": True}


class CategoryCreate(PydanticBaseModel):
    name: str = Field(..., min_length=1, max_length=100)


class CategoryUpdate(PydanticBaseModel):
    name: str | None = Field(None, min_length=1, max_length=100)
    is_active: bool | None = None


class WarehouseCreate(PydanticBaseModel):
    name: str = Field(..., min_length=1, max_length=100)
    address: str | None = None


class WarehouseUpdate(PydanticBaseModel):
    name: str | None = Field(None, min_length=1, max_length=100)
    address: str | None = None
    is_active: bool | None = None


class WarehouseResponse(PydanticBaseModel):
    id: UUID
    name: str
    address: str | None
    is_active: bool
    model_config = {"from_attributes": True}


class ProductCreate(PydanticBaseModel):
    name: str = Field(..., min_length=1, max_length=150)
    sku: str | None = Field(None, max_length=64)
    price: Decimal = Field(..., gt=0)
    category_id: UUID
    photo_id: UUID | None = None
    volume: Decimal = Field(default=Decimal("0.000"))
    weight: Decimal = Field(default=Decimal("0.000"))
    items_in_box: int = Field(default=1, gt=0)


class ProductUpdate(PydanticBaseModel):
    name: str | None = Field(None, min_length=1, max_length=150)
    sku: str | None = Field(None, max_length=64)
    price: Decimal | None = Field(None, gt=0)
    category_id: UUID | None = None
    photo_id: UUID | None = None
    volume: Decimal | None = None
    weight: Decimal | None = None
    items_in_box: int | None = Field(None, gt=0)
    is_active: bool | None = None


class ProductResponse(PydanticBaseModel):
    id: UUID
    name: str
    sku: str | None = None
    price: Decimal
    category_id: UUID
    photo_id: UUID | None = None
    volume: Decimal
    weight: Decimal
    items_in_box: int
    photo_url: str | None = None
    model_config = {"from_attributes": True}


class StockSummaryResponse(PydanticBaseModel):
    warehouse: WarehouseShortResponse
    quantity: int
    reserved_quantity: int
    available_quantity: int
    updated_at: datetime | None = None
    model_config = {"from_attributes": True}


class ProductWithStockResponse(PydanticBaseModel):
    id: UUID
    name: str
    sku: str | None = None
    price: Decimal
    volume: Decimal
    weight: Decimal
    items_in_box: int
    photo_id: UUID | None = None
    photo_url: str | None = None
    category: CategoryResponse
    stock: StockSummaryResponse | None = None
    model_config = {"from_attributes": True}


class StockCreateRequest(PydanticBaseModel):
    warehouse_id: UUID
    product_id: UUID


class StockOperationRequest(PydanticBaseModel):
    warehouse_id: UUID
    product_id: UUID
    quantity: int
    actor_type: TransactionActorType = TransactionActorType.EMPLOYEE
    created_by_id: UUID | None = None
    reference_id: UUID | None = None
    reference_type: StockReferenceType = StockReferenceType.RECEIPT


class StockAdjustRequest(PydanticBaseModel):
    warehouse_id: UUID
    product_id: UUID
    new_quantity: int
    reference_id: UUID | None = None


class StockResponse(PydanticBaseModel):
    warehouse_id: UUID
    product_id: UUID
    quantity: int
    reserved_quantity: int
    available_quantity: int
    updated_at: datetime
    model_config = {"from_attributes": True}


class StockTransactionResponse(PydanticBaseModel):
    id: UUID
    warehouse_id: UUID
    product_id: UUID
    quantity_delta: int
    transaction_type: StockTransactionType
    reference_type: StockReferenceType
    reference_id: UUID | None = None
    actor_type: TransactionActorType
    created_by_id: UUID | None = None
    created_at: datetime
    model_config = {"from_attributes": True}


class B2CStockCheckRequest(PydanticBaseModel):
    warehouse_id: UUID
    skus: list[str] = Field(..., min_length=1, max_length=100)


class B2CProductStockItem(PydanticBaseModel):
    sku: str
    product_id: UUID
    name: str
    price: Decimal
    available_quantity: int


class B2CStockCheckResponse(PydanticBaseModel):
    warehouse_id: UUID
    items: list[B2CProductStockItem]


class B2CStockItemRequest(PydanticBaseModel):
    sku: str = Field(..., min_length=1)
    quantity: int = Field(..., gt=0)


class B2CStockOperationRequest(PydanticBaseModel):
    warehouse_id: UUID
    reference_id: UUID
    items: list[B2CStockItemRequest] = Field(..., min_length=1)


class B2CStockOperationResponse(PydanticBaseModel):
    status: str = "success"
    message: str
    reference_id: UUID
    warehouse_id: UUID


# ==============================================================================
# 9. API ROUTERS (FastAPI HTTP Endpoints)
#    В новом сервисе нужно реализовать DI-провайдеры get_*_service() и auth.
# ==============================================================================


def get_warehouses_service() -> WarehousesService:
    raise NotImplementedError


def get_categories_service() -> CategoriesService:
    raise NotImplementedError


def get_products_service() -> ProductsService:
    raise NotImplementedError


def get_stocks_service() -> StockService:
    raise NotImplementedError


def get_b2c_service() -> B2CStockService:
    raise NotImplementedError


# --- Warehouses Router ---
warehouses_router = APIRouter(prefix="/api/v1/warehouses", tags=["Warehouses"])


@warehouses_router.post(
    "", response_model=WarehouseResponse, status_code=status.HTTP_201_CREATED
)
async def create_warehouse(
    dto: WarehouseCreate,
    service: Annotated[WarehousesService, Depends(get_warehouses_service)],
):
    return await service.create_warehouse(
        WarehouseCreateDTO(name=dto.name, address=dto.address)
    )


@warehouses_router.get("", response_model=list[WarehouseResponse])
async def list_warehouses(
    service: Annotated[WarehousesService, Depends(get_warehouses_service)],
    is_active: bool = Query(default=True),
):
    return await service.list(is_active=is_active)


@warehouses_router.get("/{warehouse_id}", response_model=WarehouseResponse)
async def get_warehouse(
    warehouse_id: UUID,
    service: Annotated[WarehousesService, Depends(get_warehouses_service)],
):
    warehouse = await service.get_by_id(warehouse_id)
    if not warehouse:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Warehouse {warehouse_id} not found",
        )
    return warehouse


@warehouses_router.patch("/{warehouse_id}", response_model=WarehouseResponse)
async def update_warehouse(
    warehouse_id: UUID,
    dto: WarehouseUpdate,
    service: Annotated[WarehousesService, Depends(get_warehouses_service)],
):
    try:
        return await service.update_warehouse(
            warehouse_id,
            WarehouseUpdateDTO(
                name=dto.name, address=dto.address, is_active=dto.is_active
            ),
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


# --- Categories Router ---
categories_router = APIRouter(prefix="/api/v1/categories", tags=["Categories"])


@categories_router.post(
    "", response_model=CategoryResponse, status_code=status.HTTP_201_CREATED
)
async def create_category(
    dto: CategoryCreate,
    service: Annotated[CategoriesService, Depends(get_categories_service)],
):
    try:
        return await service.create_category(CategoryCreateDTO(name=dto.name))
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_409_CONFLICT, detail=str(e))


@categories_router.get("", response_model=list[CategoryResponse])
async def get_categories(
    service: Annotated[CategoriesService, Depends(get_categories_service)],
    only_active: bool = True,
):
    return await service.get_all_categories(only_active=only_active)


@categories_router.get("/{category_id}", response_model=CategoryResponse)
async def get_category(
    category_id: UUID,
    service: Annotated[CategoriesService, Depends(get_categories_service)],
):
    category = await service.get_by_id(category_id)
    if not category:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Category {category_id} not found",
        )
    return category


@categories_router.patch("/{category_id}", response_model=CategoryResponse)
async def update_category(
    category_id: UUID,
    dto: CategoryUpdate,
    service: Annotated[CategoriesService, Depends(get_categories_service)],
):
    try:
        return await service.update_category(
            category_id, CategoryUpdateDTO(name=dto.name, is_active=dto.is_active)
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


@categories_router.delete("/{category_id}", status_code=status.HTTP_204_NO_CONTENT)
async def delete_category(
    category_id: UUID,
    service: Annotated[CategoriesService, Depends(get_categories_service)],
):
    try:
        await service.delete_category(category_id)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


# --- Products Router ---
products_router = APIRouter(prefix="/api/v1/products", tags=["Products"])


@products_router.post(
    "", response_model=ProductResponse, status_code=status.HTTP_201_CREATED
)
async def create_product(
    dto: ProductCreate,
    service: Annotated[ProductsService, Depends(get_products_service)],
):
    try:
        return await service.create_product(
            ProductCreateDTO(
                name=dto.name,
                sku=dto.sku,
                price=dto.price,
                category_id=dto.category_id,
                photo_id=dto.photo_id,
                volume=dto.volume,
                weight=dto.weight,
                items_in_box=dto.items_in_box,
            )
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_409_CONFLICT, detail=str(e))


@products_router.get("", response_model=list[ProductResponse])
async def get_products(
    service: Annotated[ProductsService, Depends(get_products_service)],
    only_active: bool = True,
):
    return await service.get_all_products(only_active=only_active)


@products_router.get("/{product_id}", response_model=ProductResponse)
async def get_product(
    product_id: UUID,
    service: Annotated[ProductsService, Depends(get_products_service)],
):
    product = await service.get_by_id(product_id)
    if not product:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Product {product_id} not found",
        )
    return product


@products_router.patch("/{product_id}", response_model=ProductResponse)
async def update_product(
    product_id: UUID,
    dto: ProductUpdate,
    service: Annotated[ProductsService, Depends(get_products_service)],
):
    try:
        return await service.update_product(
            product_id,
            ProductUpdateDTO(
                name=dto.name,
                sku=dto.sku,
                price=dto.price,
                category_id=dto.category_id,
                photo_id=dto.photo_id,
                volume=dto.volume,
                weight=dto.weight,
                items_in_box=dto.items_in_box,
                is_active=dto.is_active,
            ),
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


@products_router.delete("/{product_id}", status_code=status.HTTP_204_NO_CONTENT)
async def delete_product(
    product_id: UUID,
    service: Annotated[ProductsService, Depends(get_products_service)],
):
    try:
        await service.delete_product(product_id)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


# --- Stocks Router ---
stocks_router = APIRouter(prefix="/api/v1/stocks", tags=["Stocks"])


@stocks_router.post(
    "", response_model=StockResponse, status_code=status.HTTP_201_CREATED
)
async def create_stock(
    dto: StockCreateRequest,
    service: Annotated[StockService, Depends(get_stocks_service)],
):
    try:
        return await service.create_stock(
            StockCreateDTO(warehouse_id=dto.warehouse_id, product_id=dto.product_id)
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))


@stocks_router.post("/replenish", response_model=StockResponse)
async def add_stock(
    dto: StockOperationRequest,
    service: Annotated[StockService, Depends(get_stocks_service)],
):
    try:
        return await service.add_stock(
            StockOperationDTO(
                warehouse_id=dto.warehouse_id,
                product_id=dto.product_id,
                quantity=dto.quantity,
                actor_type=dto.actor_type,
                reference_type=dto.reference_type,
                reference_id=dto.reference_id,
                created_by_id=dto.created_by_id,
            )
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))


@stocks_router.post("/write-off", response_model=StockResponse)
async def write_off_stock(
    dto: StockOperationRequest,
    service: Annotated[StockService, Depends(get_stocks_service)],
):
    try:
        return await service.write_off(
            StockOperationDTO(
                warehouse_id=dto.warehouse_id,
                product_id=dto.product_id,
                quantity=dto.quantity,
                actor_type=dto.actor_type,
                reference_type=dto.reference_type,
                reference_id=dto.reference_id,
                created_by_id=dto.created_by_id,
            )
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))


@stocks_router.get("/transactions", response_model=list[StockTransactionResponse])
async def list_stock_transactions(
    service: Annotated[StockService, Depends(get_stocks_service)],
    warehouse_id: UUID | None = Query(default=None),
    product_id: UUID | None = Query(default=None),
    reference_id: UUID | None = Query(default=None),
):
    return await service.list_transactions(
        warehouse_id=warehouse_id,
        product_id=product_id,
        reference_id=reference_id,
    )


@stocks_router.post("/adjust", response_model=StockResponse)
async def adjust_stock(
    dto: StockAdjustRequest,
    service: Annotated[StockService, Depends(get_stocks_service)],
):
    try:
        return await service.adjust_stock(
            warehouse_id=dto.warehouse_id,
            product_id=dto.product_id,
            new_quantity=dto.new_quantity,
            reference_id=dto.reference_id,
        )
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))


@stocks_router.get("", response_model=list[ProductWithStockResponse])
async def list_warehouse_stocks(
    warehouse_id: Annotated[UUID, Query(description="ID выбираемого склада")],
    service: Annotated[StockService, Depends(get_stocks_service)],
):
    return await service.get_warehouse_inventory(warehouse_id=warehouse_id)


# --- B2C HTTP Integration Router (для общения с внешним сервисом, напр. Django) ---
b2c_router = APIRouter(prefix="/api/v1/b2c", tags=["B2C Integration"])


@b2c_router.post("/stocks/check", response_model=B2CStockCheckResponse)
async def check_stocks(
    dto: B2CStockCheckRequest,
    service: Annotated[B2CStockService, Depends(get_b2c_service)],
) -> B2CStockCheckResponse:
    try:
        result = await service.check_stocks(
            B2CStockCheckQueryDTO(warehouse_id=dto.warehouse_id, skus=dto.skus)
        )
        return B2CStockCheckResponse(
            warehouse_id=result.warehouse_id,
            items=[
                B2CProductStockItem(
                    sku=item.sku,
                    product_id=item.product_id,
                    name=item.name,
                    price=item.price,
                    available_quantity=item.available_quantity,
                )
                for item in result.items
            ],
        )
    except (WarehouseNotFoundError, WarehouseInactiveError) as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


@b2c_router.post("/stocks/reserve", response_model=B2CStockOperationResponse)
async def reserve_stocks(
    dto: B2CStockOperationRequest,
    service: Annotated[B2CStockService, Depends(get_b2c_service)],
) -> B2CStockOperationResponse:
    try:
        result = await service.reserve_stocks(
            B2CStockOperationDTO(
                warehouse_id=dto.warehouse_id,
                reference_id=dto.reference_id,
                items=[
                    B2CStockItemDTO(sku=item.sku, quantity=item.quantity)
                    for item in dto.items
                ],
            )
        )
        return B2CStockOperationResponse(
            status=result.status,
            message=result.message,
            reference_id=result.reference_id,
            warehouse_id=result.warehouse_id,
        )
    except B2CInsufficientStockError as e:
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT,
            detail={
                "error": "insufficient_stock",
                "message": e.message,
                "sku": e.sku,
                "requested": e.requested,
                "available": e.available,
                "items": e.items,
            },
        )
    except InsufficientStockError as e:
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT,
            detail={"error": "insufficient_stock", "message": str(e)},
        )
    except (WarehouseNotFoundError, WarehouseInactiveError, ProductNotFoundError) as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))
    except (InvalidOrderStateError, ValueError) as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))


@b2c_router.post("/stocks/release", response_model=B2CStockOperationResponse)
async def release_reservation(
    dto: B2CStockOperationRequest,
    service: Annotated[B2CStockService, Depends(get_b2c_service)],
) -> B2CStockOperationResponse:
    try:
        result = await service.release_reservation(
            B2CStockOperationDTO(
                warehouse_id=dto.warehouse_id,
                reference_id=dto.reference_id,
                items=[
                    B2CStockItemDTO(sku=item.sku, quantity=item.quantity)
                    for item in dto.items
                ],
            )
        )
        return B2CStockOperationResponse(
            status=result.status,
            message=result.message,
            reference_id=result.reference_id,
            warehouse_id=result.warehouse_id,
        )
    except (
        WarehouseNotFoundError,
        ProductNotFoundError,
        ReservationNotFoundError,
    ) as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))
    except (InvalidOrderStateError, ValueError) as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))


@b2c_router.post("/stocks/commit", response_model=B2CStockOperationResponse)
async def commit_sale(
    dto: B2CStockOperationRequest,
    service: Annotated[B2CStockService, Depends(get_b2c_service)],
) -> B2CStockOperationResponse:
    try:
        result = await service.commit_sale(
            B2CStockOperationDTO(
                warehouse_id=dto.warehouse_id,
                reference_id=dto.reference_id,
                items=[
                    B2CStockItemDTO(sku=item.sku, quantity=item.quantity)
                    for item in dto.items
                ],
            )
        )
        return B2CStockOperationResponse(
            status=result.status,
            message=result.message,
            reference_id=result.reference_id,
            warehouse_id=result.warehouse_id,
        )
    except (
        WarehouseNotFoundError,
        ProductNotFoundError,
        ReservationNotFoundError,
    ) as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))
    except (InvalidOrderStateError, ValueError) as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))
