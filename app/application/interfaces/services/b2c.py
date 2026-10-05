from abc import ABC, abstractmethod

from app.application.dto.b2c import (
    B2CRetailPointDTO,
    B2CStockCheckQueryDTO,
    B2CStockCheckResultDTO,
    B2CStockOperationDTO,
    B2CStockOperationResultDTO,
)


class IB2CService(ABC):
    @abstractmethod
    async def check_stocks(self, dto: B2CStockCheckQueryDTO) -> B2CStockCheckResultDTO:
        raise NotImplementedError

    @abstractmethod
    async def reserve_stocks(
        self, dto: B2CStockOperationDTO
    ) -> B2CStockOperationResultDTO:
        raise NotImplementedError

    @abstractmethod
    async def release_reservation(
        self, dto: B2CStockOperationDTO
    ) -> B2CStockOperationResultDTO:
        raise NotImplementedError

    @abstractmethod
    async def commit_sale(
        self, dto: B2CStockOperationDTO
    ) -> B2CStockOperationResultDTO:
        raise NotImplementedError

    @abstractmethod
    async def list_active_retail_points(self) -> list[B2CRetailPointDTO]:
        raise NotImplementedError
