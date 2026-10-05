from uuid import UUID

from sqlalchemy import delete as sa_delete
from sqlalchemy import select, update
from sqlalchemy.ext.asyncio import AsyncSession

from app.application.interfaces.repos.products import IProductRepository
from app.domain.entities.inventory import Product
from app.infrastructure.postgres.models.products import Product as ProductModel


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
        if model is None:
            return None

        return self._to_domain(model)

    async def get_by_sku(self, sku: str) -> Product | None:
        result = await self._session.execute(
            select(ProductModel).where(ProductModel.sku == sku)
        )

        model = result.scalar_one_or_none()
        if model is None:
            return None

        return self._to_domain(model)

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
