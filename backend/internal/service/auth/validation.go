package auth

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
)

const (
	maxPhoneLength    = 20
	maxFullNameLength = 100
	minPasswordLength = 6
	maxPasswordLength = 100
	maxPasswordBytes  = 72
)

var clientPhonePattern = regexp.MustCompile(`^\+998\d{9}$`)

func (d *CreateEmployeeDTO) normalize() error {
	if d.Role == "" {
		d.Role = domain.EmployeeRoleAgent
	}
	if err := normalizeText("phone", &d.Phone, maxPhoneLength); err != nil {
		return err
	}
	if err := normalizeText("full_name", &d.FullName, maxFullNameLength); err != nil {
		return err
	}
	if err := validatePassword(&d.Password); err != nil {
		return err
	}
	return validateRole(&d.Role)
}

func (d *UpdateEmployeeDTO) normalize() error {
	if err := normalizeText("phone", d.Phone, maxPhoneLength); err != nil {
		return err
	}
	if err := normalizeText("full_name", d.FullName, maxFullNameLength); err != nil {
		return err
	}
	if err := validatePassword(d.Password); err != nil {
		return err
	}
	return validateRole(d.Role)
}

func (d *RegisterClientDTO) normalize() error {
	d.InviteCode = strings.TrimSpace(d.InviteCode)
	if d.InviteCode == "" {
		return fmt.Errorf("%w: invite_code is required", domain.ErrValidation)
	}
	d.Phone = strings.TrimSpace(d.Phone)
	if !clientPhonePattern.MatchString(d.Phone) {
		return fmt.Errorf("%w: phone must have the format +998XXXXXXXXX", domain.ErrValidation)
	}
	if err := normalizeText("full_name", &d.FullName, maxFullNameLength); err != nil {
		return err
	}
	return validateOptionalPassword(d.Password)
}

func (d *UpdateClientDTO) normalize() error {
	if err := normalizeText("phone", d.Phone, maxPhoneLength); err != nil {
		return err
	}
	if err := normalizeText("full_name", d.FullName, maxFullNameLength); err != nil {
		return err
	}
	return validateOptionalPassword(d.Password)
}

func normalizeText(field string, value *string, maxLength int) error {
	if value == nil {
		return nil
	}
	*value = strings.TrimSpace(*value)
	if *value == "" || utf8.RuneCountInString(*value) > maxLength {
		return fmt.Errorf("%w: %s must contain from 1 to %d characters", domain.ErrValidation, field, maxLength)
	}
	return nil
}

func validatePassword(password *string) error {
	if password == nil {
		return nil
	}
	length := utf8.RuneCountInString(*password)
	if length < minPasswordLength || length > maxPasswordLength {
		return fmt.Errorf("%w: password must contain from %d to %d characters", domain.ErrValidation, minPasswordLength, maxPasswordLength)
	}
	if len(*password) > maxPasswordBytes {
		return fmt.Errorf("%w: password must not be longer than %d bytes", domain.ErrValidation, maxPasswordBytes)
	}
	return nil
}

func validateOptionalPassword(password *string) error {
	if password != nil && *password == "" {
		return nil
	}
	return validatePassword(password)
}

func validateRole(role *domain.EmployeeRole) error {
	if role != nil && !role.IsValid() {
		return fmt.Errorf("%w: unknown role '%s'", domain.ErrValidation, *role)
	}
	return nil
}
