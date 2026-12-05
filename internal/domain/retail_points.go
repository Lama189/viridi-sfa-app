package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type RetailPoint struct {
	ID                  uuid.UUID
	Name                string
	LegalName           *string
	ClientType          ClientType
	Address             string
	Landmark            *string
	ContactPerson       *string
	PhoneNumber         *string
	INN                 *string
	CheckingAccount     *string
	BankName            *string
	MFO                 *string
	OKED                *string
	Latitude            *decimal.Decimal
	Longitude           *decimal.Decimal
	PhotoID             *uuid.UUID
	CreatedByEmployeeID *uuid.UUID
	IsActive            bool
	TotalDebt           decimal.Decimal
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func NewRetailPoint(name, address string, clientType ClientType) (*RetailPoint, error) {
	if clientType == "" {
		clientType = ClientTypeC
	}
	now := time.Now().UTC()
	rp := &RetailPoint{
		ID:         uuid.New(),
		Name:       name,
		Address:    address,
		ClientType: clientType,
		IsActive:   true,
		TotalDebt:  decimal.Zero,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := rp.Validate(); err != nil {
		return nil, err
	}
	return rp, nil
}

func (r *RetailPoint) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("%w: retail point name cannot be empty", ErrValidation)
	}
	if len(r.Name) > 150 {
		return fmt.Errorf("%w: retail point name is too long", ErrValidation)
	}
	if strings.TrimSpace(r.Address) == "" {
		return fmt.Errorf("%w: retail point address cannot be empty", ErrValidation)
	}
	minLat := decimal.NewFromInt(-90)
	maxLat := decimal.NewFromInt(90)
	if r.Latitude != nil && (r.Latitude.LessThan(minLat) || r.Latitude.GreaterThan(maxLat)) {
		return fmt.Errorf("%w: latitude must be between -90 and 90", ErrValidation)
	}
	minLon := decimal.NewFromInt(-180)
	maxLon := decimal.NewFromInt(180)
	if r.Longitude != nil && (r.Longitude.LessThan(minLon) || r.Longitude.GreaterThan(maxLon)) {
		return fmt.Errorf("%w: longitude must be between -180 and 180", ErrValidation)
	}
	if r.PhoneNumber != nil && len(*r.PhoneNumber) > 20 {
		return fmt.Errorf("%w: phone number is too long", ErrValidation)
	}
	return nil
}

type RetailPointIdentity struct {
	Name    string
	Address string
}

func NewRetailPointIdentity(name, address string) RetailPointIdentity {
	return RetailPointIdentity{
		Name:    strings.ToLower(strings.TrimSpace(name)),
		Address: strings.ToLower(strings.TrimSpace(address)),
	}
}

type BulkCreateRetailPointsResult struct {
	Created []*RetailPoint
}

func (r *BulkCreateRetailPointsResult) CreatedCount() int {
	return len(r.Created)
}

type RetailPointDetails struct {
	RetailPoint *RetailPoint
	Orders      []*Order
	Debts       []*VisitDebt
}

type RetailPointAssignment struct {
	ID            uuid.UUID
	RetailPointID uuid.UUID
	EmployeeID    *uuid.UUID
}

func NewRetailPointAssignment(retailPointID uuid.UUID, employeeID *uuid.UUID) *RetailPointAssignment {
	return &RetailPointAssignment{
		ID:            uuid.New(),
		RetailPointID: retailPointID,
		EmployeeID:    employeeID,
	}
}

func (a *RetailPointAssignment) AssignEmployee(employeeID uuid.UUID) {
	a.EmployeeID = &employeeID
}

func (a *RetailPointAssignment) RemoveEmployee() {
	a.EmployeeID = nil
}

func (a *RetailPointAssignment) IsAssigned() bool {
	return a.EmployeeID != nil
}

type RetailPointMember struct {
	ID            uuid.UUID
	RetailPointID uuid.UUID
	ClientID      uuid.UUID
	CreatedAt     time.Time
}

func NewRetailPointMember(retailPointID, clientID uuid.UUID) *RetailPointMember {
	return &RetailPointMember{
		ID:            uuid.New(),
		RetailPointID: retailPointID,
		ClientID:      clientID,
		CreatedAt:     time.Now().UTC(),
	}
}

type ClientInviteCode struct {
	ID                    uuid.UUID
	RetailPointID         uuid.UUID
	EncryptedCode         string
	CodeHash              string
	CreatedByEmployeeID   uuid.UUID
	IsActive              bool
	LastActivatedClientID *uuid.UUID
	LastActivatedAt       *time.Time
	ExpiresAt             *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

func NewClientInviteCode(
	retailPointID uuid.UUID,
	encryptedCode string,
	codeHash string,
	createdByEmployeeID uuid.UUID,
	expiresIn *time.Duration,
	now time.Time,
) *ClientInviteCode {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var expiresAt *time.Time
	if expiresIn != nil {
		t := now.Add(*expiresIn)
		expiresAt = &t
	}
	return &ClientInviteCode{
		ID:                  uuid.New(),
		RetailPointID:       retailPointID,
		EncryptedCode:       encryptedCode,
		CodeHash:            codeHash,
		CreatedByEmployeeID: createdByEmployeeID,
		IsActive:            true,
		ExpiresAt:           expiresAt,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
}

func (c *ClientInviteCode) IsAvailable(now time.Time) bool {
	if !c.IsActive {
		return false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if c.ExpiresAt != nil {
		return now.Before(*c.ExpiresAt)
	}
	return true
}

func (c *ClientInviteCode) Activate(clientID uuid.UUID, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if !c.IsAvailable(now) {
		return fmt.Errorf("%w: invite code is not available", ErrInvalidInviteCode)
	}
	c.LastActivatedClientID = &clientID
	c.LastActivatedAt = &now
	c.UpdatedAt = now
	return nil
}

func (c *ClientInviteCode) Regenerate(encryptedCode, codeHash string, now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	c.EncryptedCode = encryptedCode
	c.CodeHash = codeHash
	c.IsActive = true
	c.LastActivatedClientID = nil
	c.LastActivatedAt = nil
	c.UpdatedAt = now
}

func (c *ClientInviteCode) Deactivate(now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	c.IsActive = false
	c.UpdatedAt = now
}

func (c *ClientInviteCode) ChangeExpiration(expiresAt *time.Time, now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	c.ExpiresAt = expiresAt
	c.UpdatedAt = now
}
