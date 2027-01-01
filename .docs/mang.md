# Tối ưu & chẩn đoán mạng Windows (`wj net`)

Công cụ chẩn đoán, tối ưu độ ổn định mạng (giảm jitter/ping spike, sửa DNS chậm) và khôi phục nguyên trạng cho Windows 10/11. Không áp dụng các tweak "placebo" rủi ro và luôn giữ nguyên mặc định TCP tốt của Windows (`Auto-Tuning = normal`, `RSS = enabled`, `MTU = 1500`).

## Quy trình khuyến nghị (Đo trước — Sửa sau — Kiểm chứng lại)

```powershell
wj net                     # mở menu tương tác (có tick chọn tùy chọn nâng cao)
wj net diagnose            # 1. chẩn đoán chỉ đọc (không cần Admin): DNS, ping/jitter, Wi-Fi, điểm nghẽn
wj net optimize -dry-run   # 2. xem trước thay đổi, chưa sửa máy
wj net optimize            # 3. áp dụng gói ổn định mặc định (lưu backup ~/.wj/network-backup.json, xin UAC nếu cần)
wj net verify              # 4. đo lại sau khi tối ưu để so sánh Trước vs Sau
wj net revert              # khôi phục về trạng thái gốc từ bản sao lưu
```

## Những gì gói mặc định tối ưu (an toàn, khôi phục được)
- **IPv4 DNS**: đặt `1.1.1.1`, `8.8.8.8` (có thể đổi bằng `-dns`) + `Clear-DnsClientCache`.
- **Card Wi-Fi (đọc `ValidDisplayValues` thực tế)**: hạ `Roaming Sensitivity/Aggressiveness` và `Leisure Power Save / MIMO Power Save` về mức thấp nhất hợp lệ để giảm khựng/ping spike.
- **Power Plan (AC)**: đặt Wireless Adapter Power Saving khi cắm sạc (`AC`) = Maximum Performance (`0`), giữ nguyên tiết kiệm pin khi dùng pin (`DC`).
- **Windows NetworkThrottlingIndex**: tắt bóp băng thông nền khi phát đa phương tiện (`0xFFFFFFFF`, cần khởi động lại để áp dụng trọn vẹn).
- **Windows Update Delivery Optimization**: tắt P2P upload (`DODownloadMode = 0`), tránh nghẽn upload đột ngột.

## Tùy chọn nâng cao (chỉ bật khi có nhu cầu thực tế)

Các tùy chọn này luôn chạy kèm gói mặc định. Trong danh sách tick, bỏ tick gói mặc định thì tool không đổi gì.
- `-doh`: bật DNS-over-HTTPS (`AutoUpgrade`) kèm **UDP fallback** (`AllowFallbackToUdp = True`) để Wi-Fi công cộng/captive portal không bị mất mạng. Không giảm ping game.
- `-clean-temp`: xóa file không bị khóa trong `%TEMP%`.
- `-disable-rsc`: tắt Wi-Fi RSC — **chỉ bật** khi bị khựng gói tin hoặc tụt tốc độ nặng dù sóng khỏe.
- `-disable-fast-startup`: tắt Fast Startup (`HiberbootEnabled = 0`) — chỉ cần khi driver Wi-Fi bị đơ sau khi tắt máy lâu ngày.
- `-disable-startup A,B`: tắt các app khởi động cùng Windows theo cơ chế `StartupApproved\Run` của Task Manager.

## Dùng cho script / AI agent
Thêm `-json` để xuất JSON có cấu trúc:

```powershell
wj net diagnose -json
wj net optimize -dry-run -json
wj net verify -json
```

Khi gọi `optimize` hoặc `revert` kèm `-json` mà chưa có quyền Admin, lệnh in `{"status":"elevation_required",...}` và trả mã thoát `2`.
