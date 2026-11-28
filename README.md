# SUKAMOTO INVINITE

Platform undangan pernikahan digital (Go `net/http` + `html/template` + SQLite) untuk deployment ringan di STB HG680P (ARM64 / Armbian).

## Prinsip

Preserve · Improve · Expand · Lightweight · Data Integrity

## Status (MVP end-to-end)

- Autentikasi pelanggan/admin (bcrypt, session HMAC cookie, role middleware)
- Katalog template Silver (Floral Elegant, Japanese Garden) dengan harga server-side
- Order + kode unik; paket Gold/Platinum `coming_soon` (tidak dijual di fase 1)
- Upload bukti pembayaran (MIME/magic, batas ukuran) + status order
- Panel admin: statistik, verifikasi/penolakan pembayaran, undangan draft otomatis
- Builder undangan (pasangan, maks. 2 acara, galeri maks. 10)
- Halaman publik `/undangan/{slug}`
- Skrip build ARM64, unit systemd, backup SQLite

## Menjalankan lokal

```bash
cp .env.example .env
# isi SESSION_SECRET; opsional ADMIN_EMAIL / ADMIN_PASSWORD
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server
```

Buka `http://127.0.0.1:9000`

## Alur bisnis

1. Daftar / login  
2. Pilih template Silver → buat pesanan  
3. Dashboard → Bayar → unggah bukti  
4. Admin verifikasi → undangan draft dibuat  
5. Pelanggan isi data → Publikasikan  
6. Tamu buka `/undangan/{slug}`

## Deploy HG680P

Lihat `scripts/deploy-notes.md`, `scripts/build-arm64.sh`, `scripts/sukamoto.service`, `scripts/backup.sh`.

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 go build -o sukamoto ./cmd/server
```

## Parameter menunggu konfirmasi

- Harga final Silver, rekening & QRIS resmi  
- Batas upload (`MAX_UPLOAD_MB`, default 8)  
- RSVP / buku tamu / musik pada Silver  
- Kebijakan perpanjangan & retensi data  
- Domain final undangan  

## Uji

```bash
CGO_ENABLED=1 go test ./...
CGO_ENABLED=1 go vet ./...
```
