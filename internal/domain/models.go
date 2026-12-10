package domain

import (
	"gorm.io/gorm"
)

type Event struct {
	gorm.Model
	Name        string
	Description string
	Seats       []Seat
}

type (
	SeatStatus    string
	BookingStatus string
)

const (
	StatusAvailable SeatStatus    = "AVAILABLE"
	StatusBooked    SeatStatus    = "BOOKED"
	Pending         BookingStatus = "PENDING"
	Confirmed       BookingStatus = "CONFIRMED"
	Expired         BookingStatus = "EXPIRED"
	Canceled        BookingStatus = "CANCELED"
	Rejected        BookingStatus = "REJECTED"
)

type Seat struct {
	ID         uint
	EventID    uint
	SeatCode   string
	SeatStatus SeatStatus
}

type User struct {
	gorm.Model
	Username string
	Email    string `gorm:"unique"`
	Password string
	Bookings []Booking
	RoleID   uint
	Role     Role `gorm:"foreignKey:RoleID"`
}

type Application struct {
	gorm.Model
	Name         string  `gorm:"unique;notNull"`
	ClientID     string  `gorm:"unique;notNull"`
	ClientSecret string  `gorm:"notNull"`
	Scopes       []Scope `gorm:"many2many:apps_scopes;"`
}

type Booking struct {
	gorm.Model
	UserID        uint
	BookingStatus BookingStatus
}

type Ticket struct {
	ID         uint
	ExternalID string
	BookingID  uint
	SeatID     uint
}

const (
	RoleUser       = "user"
	RoleAdmin      = "admin"
	RolePaymentGtw = "payment_gtw"
)

type Role struct {
	ID     uint
	Name   string  `gorm:"unique"`
	Scopes []Scope `gorm:"many2many:roles_scopes;"`
	Users  []User
}

type Scope struct {
	ID   uint
	Name string `gorm:"unique"`
}
