# Cài máy mới

Gõ `wj`, chọn **Ứng dụng & môi trường** rồi **Cài máy mới** để tool hỏi từng bước. Hoặc chạy từng lệnh:

```text
wj apps list                       xem app nào đã cài
wj apps install                    tick chọn riêng từng app rồi Enter cài 1 thể
wj apps install claude,codex       cài thẳng app còn thiếu
wj apps update                     tick chọn riêng từng app để cập nhật
wj tools install cli               tick chọn từng công cụ dòng lệnh + cấu hình PowerShell 5 / shell
wj tools install cli -items rg,git cài thẳng từng công cụ (hoặc -items shell-config để chỉ sửa cấu hình shell)
wj tools install wm                cài quản lý cửa sổ (không bắt buộc)
wj tools install wsl               cài WSL2 + Ubuntu (Windows)
wj update                          cập nhật wj
```

Trên Windows, `wj tools install cli` dùng **Windows PowerShell 5.1** có sẵn (không cài PowerShell 7) và tự cấu hình UTF-8, PSReadLine >= 2.2, PSFzf, Starship, zoxide, Clink cho CMD và Windows Terminal.

Thêm `-dry-run` để xem trước, không thay đổi gì.

Cài xong mà gõ lệnh không thấy thì đóng terminal và mở cái mới.

## Đổi tên từ setup-gateway

Máy đã cài bản cũ vẫn chạy được. Lần chạy đầu, tool chuyển `~/.setup-gateway` sang
`~/.wj` và tạo thêm lệnh `wj` cạnh lệnh cũ.
