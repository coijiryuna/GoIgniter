package models

import (
	"goigniter/system"
	"golang.org/x/crypto/bcrypt"
)

// User model with authentication fields.
type User struct {
	system.BaseEntity
	ID        int    `db:"id" json:"id"`
	Name      string `db:"name" json:"name"`
	Email     string `db:"email" json:"email"`
	Password  string `db:"password" json:"-"`
	Avatar    string `db:"avatar_filename" json:"-"`
	CreatedAt string `db:"created_at" json:"created_at"`
	UpdatedAt string `db:"updated_at" json:"updated_at"`
}

// UserModel provides CRUD operations for User entities.
type UserModel struct {
	*system.BaseModel
}

func NewUserModel(db *system.DB) *UserModel {
	return &UserModel{BaseModel: system.NewBaseModel(db, "users")}
}

// NewUser creates an initialized User entity.
func NewUser() *User {
	user := &User{}
	user.BaseEntity.Init(user)
	return user
}

// NewUserFromMap creates a hydrated User entity from database data.
func NewUserFromMap(data map[string]any) (*User, error) {
	user := NewUser()
	if err := user.BaseEntity.Hydrate(user, data); err != nil {
		return nil, err
	}
	return user, nil
}

// Fill applies and tracks changed attributes.
func (u *User) Fill(data map[string]any) error {
	return u.BaseEntity.Fill(u, data)
}

// HashPassword hashes a plain password.
func (u *User) HashPassword(plain string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hash)
	return nil
}

// CheckPassword verifies a plain password against the hash.
func (u *User) CheckPassword(plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(plain)) == nil
}
