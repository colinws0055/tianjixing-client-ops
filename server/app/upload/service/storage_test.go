package service

import (
	"bytes"
	"errors"
	"mime/multipart"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// makeFileHeader 用真实的 multipart 编解码构造 *multipart.FileHeader，
// 而不是手拼结构体：Size/Filename 的语义由 mime/multipart 保证，
// 手拼出的 FileHeader 测的是结构体不是解析路径。
func makeFileHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write content: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	r := multipart.NewReader(&buf, w.Boundary())
	form, err := r.ReadForm(64 << 20)
	if err != nil {
		t.Fatalf("read form: %v", err)
	}
	fhs := form.File["file"]
	if len(fhs) != 1 {
		t.Fatalf("form.File[file] 数量 = %d, want 1", len(fhs))
	}
	return fhs[0]
}

// rootEntries 列出落盘目录里的文件名，用于断言拒绝路径没有留下任何东西。
func rootEntries(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// 白名单外的扩展名一律拒绝：可执行文件、脚本，以及双扩展名（按最终扩展判定）。
func TestSaveRejectsBadExtension(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"工具.exe", "shell.php", "a.pdf.exe"} {
		fh := makeFileHeader(t, name, []byte("x"))
		_, _, err := Save(root, fh)
		if !errors.Is(err, ErrExtensionNotAllowed) {
			t.Errorf("%q 错误 = %v, want ErrExtensionNotAllowed", name, err)
		}
	}
	if got := rootEntries(t, root); len(got) != 0 {
		t.Errorf("拒绝路径仍落盘了文件: %v", got)
	}
}

// 超过 20MB 的文件在打开/拷贝之前就被拒绝。
func TestSaveRejectsOversize(t *testing.T) {
	root := t.TempDir()
	content := bytes.Repeat([]byte{0}, 20<<20+1) // 20MB + 1 字节
	fh := makeFileHeader(t, "big.jpg", content)

	storedName, size, err := Save(root, fh)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("错误 = %v, want ErrFileTooLarge", err)
	}
	if storedName != "" || size != 0 {
		t.Fatalf("拒绝时返回 (%q, %d), want (\"\", 0)", storedName, size)
	}
	if got := rootEntries(t, root); len(got) != 0 {
		t.Errorf("拒绝路径仍落盘了文件: %v", got)
	}
}

// 文件名含路径成分（..）按非法拒绝，且错误文案不回显原始文件名。
func TestSaveRejectsTraversalName(t *testing.T) {
	root := t.TempDir()
	// 直接构造 FileHeader：真实的 multipart 解析在读取端就把目录成分
	// 剥掉了（RFC 7578 §4.2），带路径的名字到不了 Save。这里的钉子
	// 守的是 Save 自身的契约——不依赖调用方先消毒。
	fh := &multipart.FileHeader{
		Filename: "../../etc/passwd.jpg",
		Size:     3,
	}

	_, _, err := Save(root, fh)
	if !errors.Is(err, ErrIllegalName) {
		t.Fatalf("错误 = %v, want ErrIllegalName", err)
	}
	// 类别化错误文案：不回显原始文件名，也不回显其中任何片段。
	msg := err.Error()
	for _, leak := range []string{"passwd", "etc", "..", "jpg"} {
		if bytes.Contains([]byte(msg), []byte(leak)) {
			t.Errorf("错误文案 %q 回显了原始文件名片段 %q", msg, leak)
		}
	}
}

// 落盘文件名是 UUID+白名单扩展名，原始文件名不出现在磁盘上。
func TestSaveRenamesToUUID(t *testing.T) {
	root := t.TempDir()
	fh := makeFileHeader(t, "客户提供的资料.pdf", []byte("%PDF-1.7 fake"))

	storedName, _, err := Save(root, fh)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	re := regexp.MustCompile(`^[0-9a-f-]{36}\.(jpg|jpeg|png|pdf|zip|docx)$`)
	if !re.MatchString(storedName) {
		t.Fatalf("落盘名 %q 不匹配 UUID+扩展名", storedName)
	}
	if _, err := os.Stat(filepath.Join(root, storedName)); err != nil {
		t.Fatalf("落盘文件不存在: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "客户提供的资料.pdf")); !os.IsNotExist(err) {
		t.Errorf("原始文件名出现在磁盘上（应已重命名）")
	}
}

// 合法文件（含大写扩展名）落盘成功、内容可完整读回；root 不存在时自动创建。
func TestSaveOK(t *testing.T) {
	// root 故意指到不存在的子目录：Save 必须 MkdirAll。
	root := filepath.Join(t.TempDir(), "uploads")

	content := []byte{0xFF, 0xD8, 0xFF, 0xE0, 'f', 'a', 'k', 'e', 0, 1, 2}
	fh := makeFileHeader(t, "photo.jpg", content)

	storedName, size, err := Save(root, fh)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if size != int64(len(content)) {
		t.Fatalf("size = %d, want %d", size, len(content))
	}

	got, err := os.ReadFile(filepath.Join(root, storedName))
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("读回内容不一致: %d 字节", len(got))
	}

	// 白名单大小写不敏感：.JPG 与 .jpg 同等对待。
	fh2 := makeFileHeader(t, "photo.JPG", content)
	storedName2, size2, err := Save(root, fh2)
	if err != nil {
		t.Fatalf("save .JPG: %v", err)
	}
	if size2 != int64(len(content)) {
		t.Fatalf(".JPG size = %d, want %d", size2, len(content))
	}
	if filepath.Ext(storedName2) != ".jpg" {
		t.Fatalf(".JPG 落盘扩展名 = %q, want 归一为 .jpg", filepath.Ext(storedName2))
	}
}
