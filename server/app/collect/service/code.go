package service

import (
	"crypto/rand"
	"math/big"
)

// 凭码红线（PRD §6.2）：8 位、去易混字符（无 0/1/I/L/O），
// crypto/rand 生成，不可预测。
const (
	// CodeCharset 凭码字符集：数字与去易混大写字母。
	CodeCharset = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	// CodeLength 凭码长度。
	CodeLength = 8
)

// GenerateCode 生成一个凭码：每位独立从字符集均匀取值（crypto/rand 的
// rand.Int 无取模偏置）。冲突由 collect_link.code 唯一索引兜底，
// CreateLink 撞码时换码重试。
func GenerateCode() (string, error) {
	b := make([]byte, CodeLength)
	max := big.NewInt(int64(len(CodeCharset)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = CodeCharset[n.Int64()]
	}
	return string(b), nil
}
