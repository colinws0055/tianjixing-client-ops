package service

import "gorm.io/gorm"

// CustomerScope 限定工单直接归属的客户；不存在与越权在读取端统一表现为查不到。
func CustomerScope(customerId int) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("customer_id = ?", customerId)
	}
}
