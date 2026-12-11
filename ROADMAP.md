# GoIgniter hardening and feature checklist

Kerjakan berurutan; item selesai sudah diuji pada project saat ini.

## Tahap 1 — Fondasi keamanan dan database

- [x] Pool database bersama dengan batas koneksi configurable.
- [x] Server-side session dengan expiry, cookie flags, dan rotasi ID.
- [x] CSRF token terikat ke session untuk request yang mengubah state.
- [x] Rate limit untuk endpoint login dan registrasi.
- [x] Security headers diterapkan pada route dan file statis.
- [x] Migration dan rollback transactional pada database yang mendukungnya.
- [x] Query Builder memvalidasi nama tabel/kolom dan bind nilai sebagai parameter.
- [x] Test session, CSRF, rate limit, security headers, dan identifier SQL.

## Tahap 2 — Keamanan aplikasi

- [x] Session store interface dengan backend Memory dan Redis opsional.
- [x] Cooldown percobaan login, password minimum/maximum, serta error autentikasi generik.
- [x] Upload helper dengan batas ukuran, MIME allowlist, nama acak, dan larangan menyimpan di `public/`.
- [x] CORS origin allowlist serta trusted-proxy CIDR; forwarded IP diabaikan jika peer tidak dipercaya.
- [x] Rule validator reusable dan diterapkan pada registrasi.
- [x] Redis integration test (jalankan dengan `GOIGNITER_REDIS_TEST_ADDR` pada environment yang menyediakan Redis).
- [x] Account cooldown/rate limiter shared lintas instance melalui Redis opsional; Memory tetap default.
- [x] Integrasikan upload helper ke form avatar profil: JPEG/PNG, batas 5 MiB, storage privat, dan route gambar terautentikasi.

## Tahap 3 — Performa dan operasi

- [x] Cache template hasil parse di production, dengan reload hanya pada development.
- [x] Cache interface dengan TTL dan backend memory/Redis.
- [x] Logger terstruktur, request ID, status code, latency, dan graceful shutdown.
- [x] Health/readiness endpoint serta metrics opsional.
- [x] Benchmark router, template, dan database pool sebelum optimasi lebih lanjut.

## Tahap 4 — Kemampuan framework

- [x] PATCH/HEAD/OPTIONS, named routes, URL generation, dan respons 405.
- [x] Database transaction API, joins, pagination, dan dialect-aware query builder.
- [x] Model CRUD terhubung penuh ke Entity, termasuk update berbasis changed fields.
- [x] Layout/partial template dan file upload/storage abstraction.
- [x] HTTP test helpers, integration test berbasis database (opt-in), dan dokumentasi API.

## Tahap 5 — Shield authentication

- [x] Session/password auth memakai akun lama dan tetap mempertahankan hash password.
- [x] Groups, direct/group permissions, listing, grant/revoke, dan route filters.
- [x] Email verification dan password reset memakai SMTP, dengan token single-use tersimpan sebagai hash.
- [x] Personal access token dengan scopes, expiry, revocation, dan last-used tracking.
- [x] TOTP MFA dengan secret terenkripsi, one-time recovery codes, dan replay protection.
- [x] OIDC login Google dan provider OIDC generik dengan state, nonce, dan PKCE.
- [x] Config, halaman login/register/reset, dokumentasi route, dan tes fokus.

## Tahap 6 — Penyempurnaan framework (dikerjakan berurutan)

- [x] Error handling terpusat untuk panic, 404, dan 405; respons production aman, detail hanya di development.
- [x] Debug toolbar development-only untuk route, filter, query, durasi, dan memori.
- [x] Validasi request terpadu dengan pesan field/form yang konsisten.
- [x] CLI inspeksi dan scaffolding tambahan (`routes`, `make:filter`, `make:command`, validasi config).
- [x] Localization/i18n dasar dengan locale fallback dan translator key-based.
- [x] Event system/hooks untuk mengurangi coupling antar fitur.
- [x] Factory data untuk testing model dan database.
- [x] HTTP response caching dengan Cache-Control dan ETag.
- [x] Job queue dan scheduler untuk pekerjaan latar/terjadwal.

## Tahap 7 — Adopsi fitur CodeIgniter 4 (dikerjakan berurutan)

- [x] View Cells: komponen view reusable yang bisa dipanggil dari template.
- [x] HTTP Client: wrapper net/http untuk request eksternal dengan retry dan timeout.
- [x] Honeypot: proteksi form dari bot spam.
- [x] Image Manipulation: resize, crop, watermark gambar.
- [x] Email: SMTP email sending general (reusable dari Shield).
- [x] API Response Formatting: standardized JSON response structure.
- [x] Content Negotiation: deteksi format respons berdasarkan Accept header.
- [x] File Download: helper untuk download file dengan resume support.
- [x] Paginator: pagination helper yang lebih lengkap dengan query string preservation.
- [x] Localization: pluralization dan currency formatting.
- [x] Throttler: rate limiting per user (selain per IP).
- [x] CLI: commands tambahan (serve, cache:clear, db:seed, dll).
- [x] Task Scheduler: cron-like scheduler yang lebih robust.
- [x] UserAgent: parsing user agent string untuk deteksi browser, platform, robot, dan device.

## Tahap 8 — Performa dan keamanan tambahan (dikerjakan berurutan)

- [x] Response Compression: gzip/brotli middleware untuk response.
- [x] Database Query Cache: cache hasil query dengan invalidation.
- [x] Template Precompilation: compile template saat build, bukan runtime (Go html/template caching).
- [x] Connection Pool Monitoring: metrics untuk pool usage.
- [x] Request/Response Streaming: streaming untuk large payloads.
- [x] Input Sanitization: XSS prevention, HTML escaping.
- [x] Output Encoding: automatic escaping di template (Go html/template).
- [x] Subresource Integrity (SRI): hash untuk CDN assets.
- [x] Request Size Limiting: batas ukuran request body.
- [x] SQL Injection Detection: deteksi pola SQL injection.
- [x] Audit Logging: log aktivitas sensitif.
- [x] Encryption at Rest: enkripsi data sensitif di database (via EncryptedField).
- [x] Rate Limiting per Endpoint: granular rate limits (via EndpointRateLimiter).
- [x] View Parser: simple template parser (CI4 style).
- [x] Encryption Service: AES encryption/decryption helper.
- [x] Redirect Helper: redirect dengan flash data.
- [x] URL Helper: URL manipulation helpers.
- [x] Array Helper: array manipulation functions.
- [x] String Helper: string manipulation (slugify, dll).
- [x] Number Helper: number formatting helpers.
- [x] Date Helper: date manipulation helpers.
- [x] Cookie Helper: advanced cookie management.

Jalankan `go run main.go migrate` secara eksplisit sebelum menggunakan Shield.
Seluruh skema Auth/Shield dikonsolidasikan dalam satu migrasi,
`migrations/002_create_auth_tables.sql`; migrasi belum dijalankan terhadap
database aktif. Varian migrasi PostgreSQL tersedia untuk skema users dan Auth,
tetapi belum diverifikasi lewat integrasi ke server PostgreSQL.
