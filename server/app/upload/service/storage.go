// Package service 提供资料文件的本地磁盘存储（R2-3，PRD F10/§7）。
//
// 本包只做「校验 + 落盘」这一件事：HTTP 侧的 multipart 绑定、
// http.MaxBytesReader 双保险与 material_file 落库在归档 handler 任务实现。
package service

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// 类别化错误：只描述类别，不回显原始文件名（PRD §5 代码评审红线——
// 原始文件名是用户输入，进错误文案等于把它再广播一遍）。
var (
	// ErrExtensionNotAllowed 扩展名不在白名单内。
	ErrExtensionNotAllowed = errors.New("不允许的文件类型")
	// ErrFileTooLarge 超出单文件大小上限。
	ErrFileTooLarge = errors.New("文件大小超出限制")
	// ErrIllegalName 文件名含路径成分，判为非法。
	ErrIllegalName = errors.New("文件名非法")
)

// allowedExtensions 扩展名白名单（PRD §7）：一律小写比对。
// 双扩展名（a.pdf.exe）取 filepath.Ext 的最终扩展，自然被拒。
var allowedExtensions = map[string]struct{}{
	".jpg":  {},
	".jpeg": {},
	".png":  {},
	".pdf":  {},
	".zip":  {},
	".docx": {},
}

// MaxFileSize 单文件大小上限（20MB，PRD §7）。
// 调用方在 HTTP 层另套 http.MaxBytesReader 作双保险；本层按
// multipart.FileHeader.Size 再拦一次，不依赖调用方记得套。
const MaxFileSize = 20 << 20

// Save 校验并把 fh 流式落盘到 root 目录下，文件名重命名为 UUID+扩展名。
//
// 返回落盘文件名（storedName，仅文件名不含路径）与实际写入字节数。
// 拒绝发生在任何字节落盘之前；写入中途失败时清理半截文件，
// 不给目录留下损坏的文件。
func Save(root string, fh *multipart.FileHeader) (storedName string, size int64, err error) {
	// 路径穿越：原始文件名含「..」一律拒绝——即便它会被 Base 摘掉
	// 目录成分，也不给「路径长什么样」留下任何想象空间；其余文件名
	// 过 filepath.Base 取纯文件名，目录成分不再参与后续判断。
	if strings.Contains(fh.Filename, "..") {
		return "", 0, ErrIllegalName
	}
	name := filepath.Base(fh.Filename)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "", 0, ErrIllegalName
	}

	ext := strings.ToLower(filepath.Ext(name))
	if _, ok := allowedExtensions[ext]; !ok {
		return "", 0, fmt.Errorf("%w（允许 jpg/jpeg/png/pdf/zip/docx）", ErrExtensionNotAllowed)
	}
	if fh.Size > MaxFileSize {
		return "", 0, fmt.Errorf("%w（上限 20MB）", ErrFileTooLarge)
	}

	if err = os.MkdirAll(root, 0o750); err != nil {
		return "", 0, fmt.Errorf("创建上传目录失败: %w", err)
	}

	src, err := fh.Open()
	if err != nil {
		return "", 0, fmt.Errorf("读取上传内容失败: %w", err)
	}
	defer src.Close()

	storedName = uuid.New().String() + ext
	dstPath := filepath.Join(root, storedName)
	// O_EXCL：UUID 撞名（或目录里被人预埋同名文件）时失败，绝不覆盖。
	dst, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", 0, fmt.Errorf("落盘失败: %w", err)
	}
	defer func() {
		if cerr := dst.Close(); cerr != nil && err == nil {
			err = cerr
			storedName, size = "", 0
		}
		if err != nil {
			// 拒绝与失败路径不留半截文件。
			_ = os.Remove(dstPath)
		}
	}()

	// 流式拷贝：multipart.File → 磁盘文件，全程不在内存里攒整份文件。
	size, err = io.Copy(dst, src)
	if err != nil {
		return "", 0, fmt.Errorf("写入上传内容失败: %w", err)
	}
	return storedName, size, nil
}
