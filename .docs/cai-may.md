# Cài máy mới

Gõ `wj`, chọn **1. Ứng dụng & môi trường** -> **1. Cài đặt** hoặc **2. Gỡ cài đặt** (tick nhiều mục rồi bấm Enter chạy 1 thể). Hoặc chạy từng lệnh:

```text
wj apps list                       xem app nào đã cài
wj apps install                    tick chọn riêng từng app rồi Enter cài 1 thể
wj apps install claude,codex       cài thẳng app còn thiếu
wj apps update                     tick chọn riêng từng app để cập nhật
wj tools shell powershell|cmd      chọn shell mặc định trên Windows (áp dụng Windows Terminal & Komorebi)
wj tools install cli               tick chọn từng công cụ dòng lệnh + cấu hình PowerShell 5 / CMD
wj tools install cli -items rg,git cài thẳng từng công cụ (hoặc -items shell-config để chỉ sửa cấu hình shell)
wj tools install wm                cài quản lý cửa sổ (không bắt buộc; Alt+Enter thường, Alt+Shift+Enter Admin)
wj tools install wsl               cài WSL2 + Ubuntu (Windows)
wj net                             chẩn đoán & tối ưu độ ổn định mạng Windows
wj update                          cập nhật wj và wj-setup (thiếu wj-setup thì cài luôn)
```

Trên Windows, `wj tools install cli` dùng **Windows PowerShell 5.1** có sẵn (không cài PowerShell 7) hoặc **CMD + Clink**, tùy theo shell mặc định bạn chọn.

Thêm `-dry-run` để xem trước, không thay đổi gì.

Cài xong mà gõ lệnh không thấy thì đóng terminal và mở cái mới.

## Đổi tên từ setup-gateway

Máy đã cài bản cũ vẫn chạy được. Lần chạy đầu, tool chuyển `~/.setup-gateway` sang
`~/.wj` và tạo thêm lệnh `wj` cạnh lệnh cũ.
