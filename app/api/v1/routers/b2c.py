from typing import Annotated

from fastapi import APIRouter, Depends, HTTPException, status

from app.api.dependencies import get_b2c_service, verify_b2c_api_key
from app.api.v1.schemas.b2c import (
    B2CProductStockItem,
    B2CRetailPointItem,
    B2CStockCheckRequest,
    B2CStockCheckResponse,
    B2CStockOperationRequest,
    B2CStockOperationResponse,
)
from app.application.dto.b2c import (
    B2CStockCheckQueryDTO,
    B2CStockItemDTO,
    B2CStockOperationDTO,
)
from app.application.interfaces.services.b2c import IB2CService
from app.core.exceptions import (
    B2CInsufficientStockError,
    InsufficientStockError,
    InvalidOrderStateError,
    ProductNotFoundError,
    ReservationNotFoundError,
    WarehouseInactiveError,
    WarehouseNotFoundError,
)

router = APIRouter(
    prefix="/api/v1/b2c",
    tags=["B2C Integration"],
    dependencies=[Depends(verify_b2c_api_key)],
)


@router.post(
    "/stocks/check",
    response_model=B2CStockCheckResponse,
    summary="Batch availability check by SKU",
)
async def check_stocks(
    dto: B2CStockCheckRequest,
    service: Annotated[IB2CService, Depends(get_b2c_service)],
) -> B2CStockCheckResponse:
    try:
        query_dto = B2CStockCheckQueryDTO(
            warehouse_id=dto.warehouse_id,
            skus=dto.skus,
        )
        result = await service.check_stocks(query_dto)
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
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=str(e),
        )


@router.post(
    "/stocks/reserve",
    response_model=B2CStockOperationResponse,
    summary="Idempotent stock reservation for B2C order",
)
async def reserve_stocks(
    dto: B2CStockOperationRequest,
    service: Annotated[IB2CService, Depends(get_b2c_service)],
) -> B2CStockOperationResponse:
    try:
        app_dto = B2CStockOperationDTO(
            warehouse_id=dto.warehouse_id,
            reference_id=dto.reference_id,
            items=[
                B2CStockItemDTO(sku=item.sku, quantity=item.quantity)
                for item in dto.items
            ],
        )
        result = await service.reserve_stocks(app_dto)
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
            detail={
                "error": "insufficient_stock",
                "message": str(e),
            },
        )
    except (WarehouseNotFoundError, WarehouseInactiveError, ProductNotFoundError) as e:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=str(e),
        )
    except InvalidOrderStateError as e:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(e),
        )
    except ValueError as e:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(e),
        )


@router.post(
    "/stocks/release",
    response_model=B2CStockOperationResponse,
    summary="Release stock reservation for cancelled B2C order",
)
async def release_reservation(
    dto: B2CStockOperationRequest,
    service: Annotated[IB2CService, Depends(get_b2c_service)],
) -> B2CStockOperationResponse:
    try:
        app_dto = B2CStockOperationDTO(
            warehouse_id=dto.warehouse_id,
            reference_id=dto.reference_id,
            items=[
                B2CStockItemDTO(sku=item.sku, quantity=item.quantity)
                for item in dto.items
            ],
        )
        result = await service.release_reservation(app_dto)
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
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=str(e),
        )
    except InvalidOrderStateError as e:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(e),
        )
    except ValueError as e:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(e),
        )


@router.post(
    "/stocks/commit",
    response_model=B2CStockOperationResponse,
    summary="Finalize sale and deduct stock for delivered B2C order",
)
async def commit_sale(
    dto: B2CStockOperationRequest,
    service: Annotated[IB2CService, Depends(get_b2c_service)],
) -> B2CStockOperationResponse:
    try:
        app_dto = B2CStockOperationDTO(
            warehouse_id=dto.warehouse_id,
            reference_id=dto.reference_id,
            items=[
                B2CStockItemDTO(sku=item.sku, quantity=item.quantity)
                for item in dto.items
            ],
        )
        result = await service.commit_sale(app_dto)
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
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=str(e),
        )
    except InvalidOrderStateError as e:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(e),
        )
    except ValueError as e:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(e),
        )


@router.get(
    "/retail-points",
    response_model=list[B2CRetailPointItem],
    summary="List active retail points with coordinates for map",
)
async def list_retail_points(
    service: Annotated[IB2CService, Depends(get_b2c_service)],
) -> list[B2CRetailPointItem]:
    points = await service.list_active_retail_points()
    return [
        B2CRetailPointItem(
            id=p.id,
            name=p.name,
            address=p.address,
            landmark=p.landmark,
            latitude=p.latitude,
            longitude=p.longitude,
        )
        for p in points
    ]
