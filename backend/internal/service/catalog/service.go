package catalog

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/storage"
	"github.com/Lama189/viridi-sfa-app/backend/internal/metrics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/disintegration/imaging"
	"github.com/gen2brain/h265/heic"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

type Service struct {
	uowManager uow.Manager
	storage    *storage.MinioStorage
	logger     *slog.Logger
}

func NewService(uowManager uow.Manager, store *storage.MinioStorage, logger *slog.Logger) *Service {
	return &Service{
		uowManager: uowManager,
		storage:    store,
		logger:     logger,
	}
}

// --- Categories ---

func (s *Service) CreateCategory(ctx context.Context, name string) (*CategoryOutputDTO, error) {
	start := time.Now()
	var res *domain.Category
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		exists, err := u.Categories().ExistsByName(ctx, name)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: category '%s' already exists", domain.ErrValidation, name)
		}
		cat := domain.NewCategory(name)
		if err := u.Categories().Add(ctx, cat); err != nil {
			return err
		}
		res = cat
		return nil
	})
	metrics.ObserveOperation("category", "create", start, err)
	return toOutputCategoryDTO(res), err
}

func (s *Service) GetCategory(ctx context.Context, id uuid.UUID) (*CategoryOutputDTO, error) {
	var res *domain.Category
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		cat, err := u.Categories().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if cat == nil {
			return domain.ErrCategoryNotFound
		}
		res = cat
		return nil
	})
	return toOutputCategoryDTO(res), err
}

func (s *Service) ListCategories(ctx context.Context, onlyActive bool) ([]*CategoryOutputDTO, error) {
	var res []*domain.Category
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Categories().ListAll(ctx, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputCategoryDTOs(res), nil
}

func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, name *string, isActive *bool) (*CategoryOutputDTO, error) {
	start := time.Now()
	var res *domain.Category
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		cat, err := u.Categories().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if cat == nil {
			return domain.ErrCategoryNotFound
		}
		if name != nil {
			cat.Name = *name
		}
		if isActive != nil {
			cat.IsActive = *isActive
		}
		if err := u.Categories().Update(ctx, cat); err != nil {
			return err
		}
		res = cat
		return nil
	})
	metrics.ObserveOperation("category", "update", start, err)
	return toOutputCategoryDTO(res), err
}

func (s *Service) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	start := time.Now()
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		cat, err := u.Categories().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if cat == nil {
			return domain.ErrCategoryNotFound
		}
		return u.Categories().Delete(ctx, id)
	})
	metrics.ObserveOperation("category", "delete", start, err)
	return err
}

// --- Warehouses ---

func (s *Service) CreateWarehouse(ctx context.Context, name string, address *string) (*WarehouseOutputDTO, error) {
	start := time.Now()
	var res *domain.Warehouse
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		exists, err := u.Warehouses().ExistsByName(ctx, name)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: warehouse '%s' already exists", domain.ErrValidation, name)
		}
		wh := domain.NewWarehouse(name, address)
		if err := u.Warehouses().Add(ctx, wh); err != nil {
			return err
		}
		res = wh
		return nil
	})
	metrics.ObserveOperation("warehouse", "create", start, err)
	return toOutputWarehouseDTO(res), err
}

func (s *Service) GetWarehouse(ctx context.Context, id uuid.UUID) (*WarehouseOutputDTO, error) {
	var res *domain.Warehouse
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}
		res = wh
		return nil
	})
	return toOutputWarehouseDTO(res), err
}

func (s *Service) ListWarehouses(ctx context.Context, isActive *bool) ([]*WarehouseOutputDTO, error) {
	var res []*domain.Warehouse
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Warehouses().List(ctx, isActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputWarehouseDTOs(res), nil
}

func (s *Service) UpdateWarehouse(ctx context.Context, id uuid.UUID, name, address *string, isActive *bool) (*WarehouseOutputDTO, error) {
	start := time.Now()
	var res *domain.Warehouse
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}
		if name != nil {
			wh.Name = *name
		}
		if address != nil {
			wh.Address = address
		}
		if isActive != nil {
			wh.IsActive = *isActive
		}
		if err := u.Warehouses().Update(ctx, wh); err != nil {
			return err
		}
		res = wh
		return nil
	})
	metrics.ObserveOperation("warehouse", "update", start, err)
	return toOutputWarehouseDTO(res), err
}

// --- Products ---

func (s *Service) CreateProduct(ctx context.Context, dto CreateProductDTO) (*ProductOutputDTO, error) {
	start := time.Now()
	var res *domain.Product
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		cat, err := u.Categories().GetByID(ctx, dto.CategoryID)
		if err != nil {
			return err
		}
		if cat == nil {
			return domain.ErrCategoryNotFound
		}
		if !cat.IsActive {
			return fmt.Errorf("%w: category is inactive", domain.ErrValidation)
		}
		if err := ensureProductNameFree(ctx, u, dto.Name); err != nil {
			return err
		}
		if dto.SKU != nil && *dto.SKU != "" {
			existing, err := u.Products().GetBySKU(ctx, *dto.SKU)
			if err != nil {
				return err
			}
			if existing != nil {
				return fmt.Errorf("%w: product with SKU '%s' already exists", domain.ErrValidation, *dto.SKU)
			}
		}

		p := domain.NewProduct(dto.CategoryID, dto.Name, dto.Price, dto.SKU, dto.PhotoID, dto.Volume, dto.Weight, dto.ItemsInBox)
		p.IKPU = dto.IKPU
		p.PackageCode = dto.PackageCode
		p.VATPercent = dto.VATPercent
		if err := u.Products().Add(ctx, p); err != nil {
			return err
		}
		res = p
		return nil
	})
	metrics.ObserveOperation("product", "create", start, err)
	return toOutputProductDTO(res), err
}

func ensureProductNameFree(ctx context.Context, u uow.UnitOfWork, name string) error {
	exists, err := u.Products().ExistsByName(ctx, name)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("%w: product named '%s' already exists", domain.ErrValidation, name)
	}
	return nil
}

func (s *Service) GetProduct(ctx context.Context, id uuid.UUID) (*ProductOutputDTO, error) {
	var res *domain.Product
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		p, err := u.Products().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p == nil {
			return domain.ErrProductNotFound
		}
		res = p
		return nil
	})
	return toOutputProductDTO(res), err
}

func (s *Service) ListProducts(ctx context.Context, onlyActive bool) ([]*ProductOutputDTO, error) {
	var res []*domain.Product
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Products().ListAll(ctx, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputProductDTOs(res), nil
}

func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, dto UpdateProductDTO) (*ProductOutputDTO, error) {
	start := time.Now()
	var res *domain.Product
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		p, err := u.Products().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p == nil {
			return domain.ErrProductNotFound
		}
		if dto.CategoryID != nil {
			cat, err := u.Categories().GetByID(ctx, *dto.CategoryID)
			if err != nil {
				return err
			}
			if cat == nil {
				return domain.ErrCategoryNotFound
			}
			if !cat.IsActive {
				return fmt.Errorf("%w: category is inactive", domain.ErrValidation)
			}
			p.CategoryID = *dto.CategoryID
		}
		if dto.Name != nil && *dto.Name != p.Name {
			if err := ensureProductNameFree(ctx, u, *dto.Name); err != nil {
				return err
			}
			p.Name = *dto.Name
		}
		if dto.SKU != nil {
			if *dto.SKU != "" {
				existing, err := u.Products().GetBySKU(ctx, *dto.SKU)
				if err != nil {
					return err
				}
				if existing != nil && existing.ID != id {
					return fmt.Errorf("%w: product with SKU '%s' already exists", domain.ErrValidation, *dto.SKU)
				}
			}
			p.SKU = dto.SKU
		}
		if dto.PhotoID != nil {
			p.PhotoID = dto.PhotoID
		}
		if dto.IKPU != nil {
			p.IKPU = dto.IKPU
		}
		if dto.PackageCode != nil {
			p.PackageCode = dto.PackageCode
		}
		if dto.VATPercent != nil {
			p.VATPercent = *dto.VATPercent
		}
		if dto.Price != nil {
			p.Price = *dto.Price
		}
		if dto.Volume != nil {
			p.Volume = *dto.Volume
		}
		if dto.Weight != nil {
			p.Weight = *dto.Weight
		}
		if dto.ItemsInBox != nil {
			p.ItemsInBox = *dto.ItemsInBox
		}
		if dto.IsActive != nil {
			p.IsActive = *dto.IsActive
		}
		if err := u.Products().Update(ctx, p); err != nil {
			return err
		}
		res = p
		return nil
	})
	metrics.ObserveOperation("product", "update", start, err)
	return toOutputProductDTO(res), err
}

func (s *Service) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	start := time.Now()
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		p, err := u.Products().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p == nil {
			return domain.ErrProductNotFound
		}
		return u.Products().Delete(ctx, id)
	})
	metrics.ObserveOperation("product", "delete", start, err)
	return err
}

// --- Stocks ---

func (s *Service) CreateStock(ctx context.Context, warehouseID, productID uuid.UUID) (*StockOutputDTO, error) {
	var res *domain.Stock
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		if err := s.validateWarehouseAndProduct(ctx, u, warehouseID, productID); err != nil {
			return err
		}
		exists, err := u.Stocks().Exists(ctx, warehouseID, productID)
		if err != nil {
			return err
		}
		if exists {
			return domain.ErrStockAlreadyExists
		}
		st, err := domain.NewStock(warehouseID, productID, 0, 0)
		if err != nil {
			return err
		}
		if err := u.Stocks().Add(ctx, st); err != nil {
			return err
		}
		res = st
		return nil
	})
	return toOutputStockDTO(res), err
}

func (s *Service) GetStock(ctx context.Context, warehouseID, productID uuid.UUID) (*StockOutputDTO, error) {
	var res *domain.Stock
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		st, err := u.Stocks().Get(ctx, warehouseID, productID)
		if err != nil {
			return err
		}
		if st == nil {
			return domain.ErrStockNotFound
		}
		res = st
		return nil
	})
	return toOutputStockDTO(res), err
}

func (s *Service) GetStocksByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*ProductWithStockOutputDTO, error) {
	var res []*uow.ProductWithStock
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, warehouseID)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}
		list, err := u.Stocks().GetStocksByWarehouse(ctx, warehouseID)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputProductWithStockDTOs(res), nil
}

func (s *Service) IncreaseStock(ctx context.Context, dto StockOperationDTO) (*StockOutputDTO, error) {
	var res *domain.Stock
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		if err := s.validateWarehouseAndProduct(ctx, u, dto.WarehouseID, dto.ProductID); err != nil {
			return err
		}
		st, err := u.Stocks().GetForUpdate(ctx, dto.WarehouseID, dto.ProductID)
		if err != nil {
			return err
		}
		if st == nil {
			st, err = domain.NewStock(dto.WarehouseID, dto.ProductID, 0, 0)
			if err != nil {
				return err
			}
			if err := u.Stocks().Add(ctx, st); err != nil {
				return err
			}
		}
		if err := st.Increase(dto.Quantity); err != nil {
			return err
		}
		if err := u.Stocks().Update(ctx, st); err != nil {
			return err
		}
		refID := uuid.New()
		if dto.ReferenceID != nil {
			refID = *dto.ReferenceID
		}
		tx := domain.NewStockTransaction(dto.WarehouseID, dto.ProductID, dto.Quantity, domain.StockTxReceipt, dto.ReferenceType, refID, dto.ActorType, dto.CreatedByID)
		if err := u.StockTransactions().Add(ctx, tx); err != nil {
			return err
		}
		res = st
		return nil
	})
	return toOutputStockDTO(res), err
}

func (s *Service) AdjustStock(ctx context.Context, dto StockOperationDTO, newQuantity int) (*StockOutputDTO, error) {
	var res *domain.Stock
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		st, err := u.Stocks().GetForUpdate(ctx, dto.WarehouseID, dto.ProductID)
		if err != nil {
			return err
		}
		if st == nil {
			return domain.ErrStockNotFound
		}
		delta, err := st.Adjust(newQuantity)
		if err != nil {
			return err
		}
		if err := u.Stocks().Update(ctx, st); err != nil {
			return err
		}
		refID := uuid.New()
		if dto.ReferenceID != nil {
			refID = *dto.ReferenceID
		}
		tx := domain.NewStockTransaction(dto.WarehouseID, dto.ProductID, delta, domain.StockTxAdjustment, domain.StockRefInventory, refID, dto.ActorType, dto.CreatedByID)
		if err := u.StockTransactions().Add(ctx, tx); err != nil {
			return err
		}
		res = st
		return nil
	})
	return toOutputStockDTO(res), err
}

func (s *Service) WriteOffStock(ctx context.Context, dto StockOperationDTO) (*StockOutputDTO, error) {
	var res *domain.Stock
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		st, err := u.Stocks().GetForUpdate(ctx, dto.WarehouseID, dto.ProductID)
		if err != nil {
			return err
		}
		if st == nil {
			return domain.ErrStockNotFound
		}
		if err := st.WriteOff(dto.Quantity); err != nil {
			return err
		}
		if err := u.Stocks().Update(ctx, st); err != nil {
			return err
		}
		refID := uuid.New()
		if dto.ReferenceID != nil {
			refID = *dto.ReferenceID
		}
		tx := domain.NewStockTransaction(dto.WarehouseID, dto.ProductID, -dto.Quantity, domain.StockTxWriteOff, domain.StockRefWriteOff, refID, dto.ActorType, dto.CreatedByID)
		if err := u.StockTransactions().Add(ctx, tx); err != nil {
			return err
		}
		res = st
		return nil
	})
	return toOutputStockDTO(res), err
}

func (s *Service) ReserveStocksBatchInTx(ctx context.Context, u uow.UnitOfWork, dto StockBatchOperationDTO) error {
	return s.applyBatchOp(ctx, u, dto, domain.StockTxReservation, func(st *domain.Stock, qty int) (int, error) {
		return -qty, st.Reserve(qty)
	})
}

func (s *Service) ReleaseReservationBatchInTx(ctx context.Context, u uow.UnitOfWork, dto StockBatchOperationDTO) error {
	return s.applyBatchOp(ctx, u, dto, domain.StockTxCancelReservation, func(st *domain.Stock, qty int) (int, error) {
		return qty, st.ReleaseReservation(qty)
	})
}

func (s *Service) SellReservedBatchInTx(ctx context.Context, u uow.UnitOfWork, dto StockBatchOperationDTO) error {
	return s.applyBatchOp(ctx, u, dto, domain.StockTxSale, func(st *domain.Stock, qty int) (int, error) {
		return -qty, st.Sell(qty)
	})
}

func (s *Service) applyBatchOp(
	ctx context.Context,
	u uow.UnitOfWork,
	dto StockBatchOperationDTO,
	txType domain.StockTransactionType,
	op func(st *domain.Stock, qty int) (int, error),
) error {
	if len(dto.Items) == 0 {
		return nil
	}
	productIDs := make([]uuid.UUID, 0, len(dto.Items))
	for _, it := range dto.Items {
		productIDs = append(productIDs, it.ProductID)
	}
	stocks, err := u.Stocks().GetManyForUpdate(ctx, dto.WarehouseID, productIDs)
	if err != nil {
		return err
	}
	stockMap := make(map[uuid.UUID]*domain.Stock, len(stocks))
	for _, st := range stocks {
		stockMap[st.ProductID] = st
	}
	for _, it := range dto.Items {
		st, ok := stockMap[it.ProductID]
		if !ok {
			return domain.ErrStockNotFound
		}
		delta, err := op(st, it.Quantity)
		if err != nil {
			return err
		}
		if err := u.Stocks().Update(ctx, st); err != nil {
			return err
		}
		tx := domain.NewStockTransaction(dto.WarehouseID, it.ProductID, delta, txType, dto.ReferenceType, dto.ReferenceID, dto.ActorType, dto.CreatedByID)
		if err := u.StockTransactions().Add(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListStockTransactions(ctx context.Context, warehouseID, productID, referenceID *uuid.UUID) ([]*StockTransactionOutputDTO, error) {
	var res []*domain.StockTransaction
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		if referenceID != nil {
			list, err := u.StockTransactions().ListByReference(ctx, *referenceID)
			res = list
			return err
		}
		if productID != nil {
			list, err := u.StockTransactions().ListByProduct(ctx, *productID)
			res = list
			return err
		}
		if warehouseID != nil {
			list, err := u.StockTransactions().ListByWarehouse(ctx, *warehouseID)
			res = list
			return err
		}
		list, err := u.StockTransactions().ListAll(ctx)
		res = list
		return err
	})
	if err != nil {
		return nil, err
	}
	return toOutputStockTransactionDTOs(res), nil
}

func (s *Service) validateWarehouseAndProduct(ctx context.Context, u uow.UnitOfWork, warehouseID, productID uuid.UUID) error {
	wh, err := u.Warehouses().GetByID(ctx, warehouseID)
	if err != nil {
		return err
	}
	if wh == nil {
		return domain.ErrWarehouseNotFound
	}
	if !wh.IsActive {
		return domain.ErrWarehouseInactive
	}
	p, err := u.Products().GetByID(ctx, productID)
	if err != nil {
		return err
	}
	if p == nil {
		return domain.ErrProductNotFound
	}
	if !p.IsActive {
		return domain.ErrProductInactive
	}
	return nil
}

// --- Media ---

func (s *Service) UploadMedia(
	ctx context.Context,
	uploadedBy uuid.UUID,
	bucket domain.MediaBucket,
	data []byte,
	contentType string,
	filename *string,
	prefix *string,
) (*MediaFileOutputDTO, error) {
	if len(data) > 15*1024*1024 {
		return nil, fmt.Errorf("%w: file exceeds 15MB limit", domain.ErrValidation)
	}

	prepared, thumb, outCT, ext, err := processImage(data, contentType)
	if err != nil {
		return nil, err
	}

	mediaID := uuid.New()
	origObj := fmt.Sprintf("%s.%s", mediaID, ext)
	thumbObj := fmt.Sprintf("%s_thumb.%s", mediaID, ext)
	if prefix != nil && *prefix != "" {
		origObj = fmt.Sprintf("%s/original/%s", *prefix, origObj)
		thumbObj = fmt.Sprintf("%s/thumbnail/%s", *prefix, thumbObj)
	}

	mf := domain.NewMediaFile(string(bucket), origObj, outCT, int64(len(prepared)), uploadedBy, &thumbObj, filename)

	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		return u.MediaObjects().Add(ctx, mf)
	}); err != nil {
		return nil, err
	}

	origName := ""
	if filename != nil {
		origName = *filename
	}
	if _, err := s.storage.Upload(ctx, string(bucket), origObj, prepared, outCT, origName); err != nil {
		return nil, err
	}
	if _, err := s.storage.Upload(ctx, string(bucket), thumbObj, thumb, outCT, origName); err != nil {
		return nil, err
	}

	return toOutputMediaFileDTO(mf), nil
}

func (s *Service) GetMediaContent(ctx context.Context, mediaID uuid.UUID) ([]byte, string, error) {
	var mf *domain.MediaFile
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.MediaObjects().GetByID(ctx, mediaID)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrMediaNotFound
		}
		mf = found
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	data, _, err := s.storage.Download(ctx, mf.Bucket, mf.OriginalObjectName)
	return data, mf.ContentType, err
}

func (s *Service) GetMediaThumbnail(ctx context.Context, mediaID uuid.UUID) ([]byte, string, error) {
	var mf *domain.MediaFile
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.MediaObjects().GetByID(ctx, mediaID)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrMediaNotFound
		}
		mf = found
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	objName := mf.OriginalObjectName
	if mf.ThumbnailObjectName != nil {
		objName = *mf.ThumbnailObjectName
	}
	data, _, err := s.storage.Download(ctx, mf.Bucket, objName)
	return data, mf.ContentType, err
}

func decodeImage(data []byte) (image.Image, error) {
	if len(data) >= 8 && string(data[4:8]) == "ftyp" {
		return heic.Decode(bytes.NewReader(data), heic.Options{AutoRotate: true})
	}
	return imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
}

func processImage(data []byte, contentType string) (prepared, thumb []byte, outCT, ext string, err error) {
	img, decErr := decodeImage(data)
	if decErr != nil {
		return nil, nil, "", "", fmt.Errorf("%w: unsupported or corrupted image", domain.ErrValidation)
	}

	resized := imaging.Fit(img, 1920, 1920, imaging.Lanczos)
	resized = imaging.OverlayCenter(imaging.New(resized.Bounds().Dx(), resized.Bounds().Dy(), color.White), resized, 1)
	thumbImg := imaging.Fill(resized, 256, 256, imaging.Center, imaging.Lanczos)

	var origBuf bytes.Buffer
	if err := jpeg.Encode(&origBuf, resized, &jpeg.Options{Quality: 85}); err != nil {
		return nil, nil, "", "", err
	}
	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, thumbImg, &jpeg.Options{Quality: 75}); err != nil {
		return nil, nil, "", "", err
	}
	return origBuf.Bytes(), thumbBuf.Bytes(), "image/jpeg", "jpg", nil
}
