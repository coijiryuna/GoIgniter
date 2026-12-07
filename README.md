# GoIgniter

GoIgniter adalah web framework mandiri yang mengadopsi arsitektur, kemudahan penggunaan, dan pola MVC milik CodeIgniter 4, namun dibangun sepenuhnya menggunakan bahasa Go (mengutamakan standard library `net/http` dan `html/template`).

Panduan HTML terpadu untuk framework GoIgniter, database, dan Shield tersedia di
[docs/index.html](./docs/index.html).

## Struktur Folder

```
GoIgniter/
├── app/
│   ├── Config/
│   │   └── Routes.go
│   ├── Controllers/
│   │   └── HomeController.go
│   ├── Models/
│   │   └── UserModel.go
│   └── Views/
│       └── welcome.html
├── system/
│   ├── app.go
│   ├── controller.go
│   ├── database.go
│   ├── env.go
│   ├── extras.go
│   ├── filter.go
│   └── router.go
├── public/
│   └── app.css
├── main.go
├── go.mod
└── .env
```

## Instalasi

```bash
git clone https://github.com/coijiryuna/GoIgniter
cd GoIgniter
go mod tidy
```

## Menjalankan Aplikasi

```bash
go run main.go
```

Akses di browser: `http://localhost:8080/`

## CLI: Membuat Controller Baru

```bash
go run main.go make:controller NamaController
```

File controller baru akan dibuat otomatis di `app/Controllers/NamaController.go`.

CLI lain:

```bash
go run main.go make:entity Product
go run main.go make:model Product
go run main.go make:migration create_products
go run main.go make:seeder UserSeeder
go run main.go migrate
go run main.go migrate:rollback
go run main.go db:seed
go run main.go db:seed UserSeeder
```

Seeder SQL disimpan di `database/seeders/`. `db:seed` menjalankan semua file
`.sql` secara urut; nama seeder opsional membatasi eksekusi ke satu file.
Seeder tidak dicatat sebagai sudah berjalan, sehingga dapat dijalankan ulang:
buat operasi seed idempotent (misalnya dengan unique key dan upsert).

Migration runner mendukung file SQL generik serta varian per driver. File
`NamaMigration.postgres.sql` dipilih untuk PostgreSQL jika tersedia; jika tidak,
runner menggunakan `NamaMigration.sql`. Rollback PostgreSQL dapat memakai
`NamaMigration.down.postgres.sql`, dengan fallback ke `NamaMigration.down.sql`.
Migrations `001` dan `002` menyediakan SQL PostgreSQL khusus; migration avatar
`003` memakai SQL yang sama untuk MySQL dan PostgreSQL. Pada PostgreSQL,
`updated_at` tidak mendapat perilaku otomatis MySQL; endpoint aplikasi yang
mengubah user menetapkan timestamp tersebut secara eksplisit.

## Konfigurasi (.env)

Saat aplikasi dijalankan dari root project, loader di `app/Config` memuat
konfigurasi aktif dari `.env`. `.env.example` hanya berfungsi sebagai referensi
dan tidak dibaca oleh aplikasi. Environment variable dari process/OS yang sudah
terpasang tetap memiliki prioritas atas nilai di file `.env`.

### Struktur konfigurasi aplikasi

Pengaturan aplikasi dikelompokkan di `app/Config`:

```text
app/Config/
├── Config.go     # pemuatan .env, environment override, dan komposisi config
├── Server.go
├── Database.go
├── Session.go
├── Security.go
├── Cache.go
└── Routes.go
```

`main.go` memuat konfigurasi sekali saat startup, lalu mengirim opsi bertipe ke
API `system`. Paket `system` menyediakan perilaku dan opsi generik, bukan tempat
untuk menyimpan nilai khusus aplikasi. Untuk menambahkan pengaturan baru yang
masih memakai kemampuan yang tersedia:

1. Tambahkan field dan parser di file bagian `app/Config` terkait.
2. Masukkan hasilnya ke `Config` dan `LoadFromEnvironment()` di
   `app/Config/Config.go`.
3. Tambahkan tes validasi/default dan dokumentasikan key-nya di `.env.example`.

Ubah `system` hanya sekali jika fitur baru memang membutuhkan API/kemampuan
framework baru; nilai aplikasi dan pemetaan `.env` berikutnya tetap dikelola di
`app/Config`.

Contoh memakai cache dari konfigurasi aplikasi:

```go
cfg, err := config.Load()
if err != nil {
    return err
}
appCache, err := cfg.Cache.New()
if err != nil {
    return err
}
defer appCache.Close()
```

Saat menggunakan `DefaultDB`, pasang pool yang sudah dipetakan dari konfigurasi
sebelum controller mengaksesnya:

```go
if cfg.Database.Configured {
    if err := system.ConfigureDefaultDatabase(cfg.Database.Options); err != nil {
        return err
    }
}
```

Konfigurasi database membaca key 
```key
----
`database.default.DBDriver`,
`database.default.hostname`, 
`database.default.database`,
`database.default.username`, 
`database.default.password`,
`database.default.port` 
----
```
dari `.env`. Key tersebut diprioritaskan; `DB_DRIVER`
dan `DB_SOURCE` hanya digunakan bila konfigurasi database bergaya CI4 tidak
lengkap. Aplikasi tidak memakai kredensial database default yang di-hardcode.

`app.baseURL` menentukan alamat listen jika URL menyertakan port. Gunakan
`APP_ADDR` untuk override alamat listen secara eksplisit, misalnya `:8080`.
Set `CI_ENVIRONMENT=production` untuk menyimpan template hasil parse di cache;
mode development (default) membaca ulang template pada setiap request.
Pool database, masa hidup session, rate limit, dan timeout server dapat
diatur dengan key 
```key
----
`database.default.max_open_conns`,
`database.default.max_idle_conns`,
`database.default.conn_max_lifetime_seconds`, 
`session.expiration`,
`session.cookie_secure`, 
`security.rate_limit_login`,
`security.rate_limit_register`,
`security.rate_limit_window_seconds`,
`security.rate_limit_avatar`,  
`server.*_timeout_seconds`.
`server.shutdown_timeout_seconds` 
----
```
membatasi waktu untuk menyelesaikan request
aktif saat proses menerima SIGINT atau SIGTERM. Setiap request menghasilkan
log JSON terstruktur ke stdout yang mencakup request ID buatan server, method,
path tanpa query string, status, jumlah byte, dan durasi. Request ID juga
tersedia di header respons `X-Request-ID`. Session Redis
opsional menggunakan
```
`session.driver=Redis`, 
`session.redis_addr`, 
`session.redis_password`,
`session.redis_db`,
`session.redis_prefix`. 
```
Nilai `session.driver = Memory` pada `.env` aktif
tetap memakai backend memory.
Untuk berbagi rate limit dan cooldown login antar-instance, atur
`security.shared_state=Redis`; backend Memory tetap menjadi default. Store
keamanan memakai koneksi Redis yang sama konfigurasinya (`session.redis_addr`,
`session.redis_password`, `session.redis_db`) dengan prefix opsional
`security.redis_prefix`. Jika Redis yang dipilih tidak tersedia, startup atau
request terkait gagal secara eksplisit; proteksi tidak dialihkan diam-diam ke
memory. Cache menggunakan `cache.driver=Memory` secara default; pilih `Redis`
untuk shared cache dengan key `cache.redis_addr`, `cache.redis_password`,
`cache.redis_db`, dan `cache.redis_prefix` (alamat/password/database memakai
konfigurasi `session.redis_*` sebagai fallback). Untuk aplikasi, buat cache
dengan `cfg.Cache.New()` agar pilihan backend berasal dari konfigurasi bertipe.
`system.NewCacheFromEnv()` dipertahankan hanya untuk kompatibilitas pemanggil lama.
Nilai cache diserialisasi sebagai JSON, TTL harus positif, dan operasi
melaporkan error backend/serialisasi.

Avatar profil tersedia di `/profile`; unggahan JPEG/PNG maksimal 5 MiB
disimpan di luar `public/` (default `writable/uploads/avatars`), dibatasi
dimensi 4096x4096, dan dilayani melalui route yang memerlukan autentikasi.
Jalankan `go run main.go migrate`
untuk menambahkan kolom `avatar_filename` sebelum menggunakan fitur ini;
direktori penyimpanan dapat diubah lewat `security.avatar_upload_dir`.

Endpoint GET/HEAD `/healthz` melaporkan liveness proses dan `/readyz` menjalankan
readiness checks yang terdaftar pada `App`. Entrypoint utama otomatis memeriksa
database jika konfigurasi driver database tersedia; kegagalan memberi HTTP 503
dengan body generik. Check dibatasi `server.readiness_check_timeout_seconds`
(default 2 detik). Metrik Prometheus sederhana di `/metrics` tidak aktif secara
default; aktifkan dengan `server.metrics_enabled=true`. Metrik hanya memakai
label method/status (tanpa path atau data pengguna). Batasi akses endpoint
metrics melalui firewall atau reverse proxy di production.

## Routing

Daftarkan rute di `app/Config/Routes.go`:

```go
func Routes(router *system.Router) {
    home := &controllers.HomeController{}
    router.Get("/", func(base *system.BaseController) {
        home.BaseController = *base
        home.Index()
    })
    router.Post("/users", func(base *system.BaseController) {
        _ = base.JSON(201, map[string]string{"message": "User dibuat"})
    }, "auth")
}
```

## Controller

```go
type HomeController struct {
    system.BaseController
}

func (h *HomeController) Index() {
    data := struct {
        Title   string
        Message string
    }{Title: "Selamat Datang", Message: "GoIgniter berjalan."}
    _ = h.RenderView("welcome.html", data)
}
```

## Database & Query Builder

```go
db, _ := system.Open("mysql", "user:pass@tcp(127.0.0.1:3306)/dbname")
rows, _ := db.Table("users").Where("id", 1).Get()
db.Table("users").Insert(map[string]any{"name": "Budi", "email": "budi@example.com"})
```

Driver yang saat ini terdaftar: MySQL (`github.com/go-sql-driver/mysql`) dan PostgreSQL (`github.com/lib/pq`). Query Builder dan migration runner memilih placeholder serta migration SQL sesuai driver.

## Filters / Middleware

`app/Config/Filters.go` berperan seperti konfigurasi Filters CI4: `Aliases`
mendaftarkan nama filter yang dapat dipakai rute, sedangkan `GlobalBefore` dan
`GlobalAfter` menentukan filter yang berlaku untuk semua rute pada fase masing-masing.
Filter bawaan mencakup `auth`, `csrf`, `security-headers`, dan rate limit.
Tambahkan alias di `DefaultFilters` untuk mendaftarkan filter aplikasi baru.
Rute tetap merujuk alias, misalnya `router.Post("/users", handler, "auth")`.

CORS didaftarkan sebagai filter global jika `security.cors_origins` diisi.
Gunakan origin eksplisit, khususnya saat credentials diaktifkan. CSP dapat
diubah lewat `security.content_security_policy`. Kebijakan avatar (ukuran,
dimensi, jumlah piksel, dan MIME JPEG/PNG yang diizinkan) diatur lewat
`security.avatar_*`; batas body multipart harus lebih besar dari batas ukuran
avatar. Daftarkan `security.trusted_proxies` sebagai daftar CIDR hanya untuk
proxy yang Anda kendalikan.

## Fitur Tambahan

- **Entity Classes**: `system.BaseEntity` — Fill, Hydrate, Get, Set, ToMap, dan change tracking
- **Model Classes**: `system.BaseModel` — Find, FindAll, Save, Update, dan Delete
- **Migration CLI**: `migrate`, `migrate:rollback`, dan `make:migration`
- **CSRF**: filter token untuk request POST/PUT/PATCH/DELETE
- **Session**: session server-side dengan expiry dan rotasi session ID ketika login
- **Session backend**: Memory default, Redis optional melalui `.env`
- **Rate limiting**: batas request login, registrasi, dan unggah avatar per IP
- **Account cooldown**: blok sementara percobaan login gagal; Memory default, Redis dapat dibagi antar-instance
- **Security headers**: CSP, frame protection, nosniff, HSTS pada HTTPS
- **DB pool**: pool koneksi default terpusat dan dapat dikonfigurasi melalui `.env`
- **Template rendering**: cache template hasil parse hanya pada production
- **Operasional HTTP**: log JSON per request, request ID server-side, status/latency/bytes, dan graceful shutdown pada SIGINT/SIGTERM
- **Health dan metrics**: `/healthz`, `/readyz`, readiness checks, serta endpoint Prometheus opt-in
- **Routing**: PATCH/HEAD/OPTIONS, named routes, URL generation, automatic OPTIONS, dan 405 dengan header `Allow`
- **Query Builder**: transaksi, INNER/LEFT JOIN, pagination maksimal 1000 baris, placeholder dan quoting sesuai MySQL/PostgreSQL
- **Entity CRUD**: model dapat hydrate entity dan memperbarui hanya field yang berubah melalui `Fill`/`Set`
- **Template composition**: layout, view, dan partial bernama dengan validasi traversal/symlink
- **Storage abstraction**: interface `UploadStorage` dan private local backend dengan random filename
- **Testing**: HTTP test client in-process, opt-in database integration tests, dan benchmark router/template/pool
- **Migration safety**: migration dan rollback menggunakan transaction (perhatikan batasan DDL MySQL)
- **Validation**: `system.NewValidator()` — Required, Email, MinLen, MaxLen, MaxBytes, In, Numeric, URL, Matches
- **Upload helper**: `system.SaveUploadedFile()` — MIME allowlist, size cap, nama acak, storage di luar `public/`
- **Cache**: `cfg.Cache.New()` — konfigurasi app bertipe dengan backend Memory/Redis; cache memakai JSON, TTL, dan error eksplisit
- **Security**: `system.NewSecurity(tokenName, headerName, expires)` — CSRF token & security headers

Contoh cache terkonfigurasi dari `cfg` hasil `config.Load()`:

```go
cache, err := cfg.Cache.New()
if err != nil {
    return err
}
defer cache.Close()

if err := cache.Set("user:42", user, 5*time.Minute); err != nil {
    return err
}
var cachedUser User
found, err := cache.GetInto("user:42", &cachedUser)
```

Lihat [ROADMAP.md](./ROADMAP.md) untuk checklist fitur yang sudah selesai dan
prioritas berikutnya. Migration saat ini menganggap file `.sql` berisi statement
yang dipisahkan titik koma; stored procedure dan semicolon dalam string belum
didukung. MySQL dapat melakukan implicit commit untuk DDL, sehingga rollback
transaksi database tidak selalu membatalkan perubahan skema.

## Routing Lanjutan

```go
// Match: beberapa method sekaligus
router.Match([]string{"GET", "POST"}, "/contact", handler)

router.Patch("/users/:id", updateUser)
router.Head("/health", headHandler)
router.Options("/users", optionsHandler)

if err := router.AddNamedRoute("users.show", http.MethodGet, "/users/:id", showUser); err != nil {
    return err
}
userURL, err := router.URLFor("users.show", map[string]string{"id": "42"})
if err != nil {
    return err
}

// Resource: RESTful routes (index, show, create, update, delete)
router.Resource("users", handler, "auth")

// Group: prefix + filter bersama
if err := router.Group("/admin", func(r *system.Router) {
    r.Get("/dashboard", handler)
}, "auth"); err != nil {
    return err
}
```

HEAD otomatis memakai handler GET yang cocok jika tidak ada handler HEAD
khusus, tetapi body respons dihilangkan. OPTIONS otomatis mengembalikan 204
dan header `Allow` untuk path yang dikenal. Method yang dikenal tetapi tidak
terdaftar untuk path tersebut menghasilkan 405 dan `Allow`; path tak dikenal
tetap menghasilkan 404.

## Database Transactions, Joins, dan Pagination

```go
err := db.Transaction(ctx, func(tx *system.Tx) error {
    _, err := tx.Table("users").Insert(map[string]any{"name": "Ada"})
    return err // error membatalkan transaksi; nil melakukan commit
})

page, err := db.Table("users").
    Select("users.id", "users.name", "posts.title").
    LeftJoin("posts", "users.id", "=", "posts.user_id").
    Where("users.active", true).
    OrderByDirection("users.id", "DESC").
    Paginate(1, 20)
```

`Paginate(page, perPage)` membatasi `perPage` ke 1–1000 dan mengembalikan
`Rows`, `Total`, serta `TotalPages`. Identifier dan operator join divalidasi;
nilai query tetap dikirim sebagai parameter. Placeholder, quoting identifier,
dan pengambilan ID insert menyesuaikan MySQL atau PostgreSQL.

## Entity-Backed Model CRUD

```go
model := models.NewUserModel(db)
user := models.NewUser()
if err := user.Fill(map[string]any{"name": "Ada", "email": "ada@example.test"}); err != nil {
    return err
}
id, err := model.Save(user)
if err != nil {
    return err
}

if err := user.Fill(map[string]any{"name": "Ada Lovelace"}); err != nil {
    return err
}
if _, err := model.UpdateEntity(id, user); err != nil {
    return err
}
found, err := model.FindInto(id, user)
var users []*models.User
err = model.FindAllInto(&users, 100)
```

`Save` menyisipkan field entity dan mengosongkan change tracking setelah sukses.
`UpdateEntity` hanya menyimpan field yang diubah dengan `Fill`/`Set`; assignment
field langsung tidak masuk change tracking. `FindInto` dan `FindAllInto`
menghidrasi entity tanpa menandai field sebagai berubah. Operasi `Find`,
`FindAll`, `Update`, dan `Delete` berbasis map tetap tersedia.

## Layout, Partial, dan File Storage

Layout dan view memakai named templates bawaan `html/template`; partial file
dapat menambahkan definisi template:

```go
err := controller.RenderLayoutWithPartials(
    "layout.html",
    "users/index.html",
    []string{"partials/navigation.html"},
    data,
)
```

Layout dapat memanggil `{{template "content" .}}` dan partial bernama lainnya.
Semua file harus berada di bawah direktori view yang dikonfigurasi; traversal
path dan symlink yang keluar dari direktori ditolak.

`system.UploadStorage` menyediakan operasi `Save`, `Open`, dan `Delete`.
Implementasi `LocalUploadStorage` menyimpan file secara privat; nama file
dibuat acak, MIME/ukuran divalidasi, dan direktori di dalam `public/` ditolak:

```go
storage := system.LocalUploadStorage{Directory: "writable/uploads"}
filename, err := storage.Save(file, header, system.UploadConfig{
    MaxBytes: 5 << 20,
    AllowedMIMETypes: []string{"image/png"},
})
```

## HTTP Testing dan Benchmark

`goigniter/system/testkit` menyediakan client HTTP in-process yang mempertahankan
cookies tanpa membuka port:

```go
client := testkit.NewHTTPClient(app.Router)
response, err := client.Request(http.MethodGet, "/", nil, nil)
```

Jalankan benchmark router, cache template, dan overhead pool tanpa koneksi
eksternal:

```bash
go test ./system -run '^$' -bench 'Benchmark(RouterDispatch|TemplateRenderCached|DatabasePoolPing)$' -benchmem
```

Snapshot verifikasi pada Go 1.26.4, Linux/amd64, Intel Core i3-8130U:

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Router dispatch | 1634 | 544 | 6 |
| Cached template render | 34028 | 2528 | 36 |
| In-process DB pool ping | 357.3 | 0 | 0 |

Angka tersebut hanya baseline pada mesin di atas, bukan target performa.
`BenchmarkConfiguredDatabasePoolPing` mengukur koneksi database nyata bila
`GOIGNITER_BENCH_DATABASE_DRIVER` dan `GOIGNITER_BENCH_DATABASE_DSN` disediakan.
Tes integrasi database juga opt-in dan membuat tabel bernama unik lalu
menghapusnya:

```bash
GOIGNITER_TEST_DATABASE_DRIVER=postgres \
GOIGNITER_TEST_DATABASE_DSN='postgres://user:password@localhost:5432/testdb?sslmode=disable' \
go test ./system -run TestDatabaseIntegrationQueriesTransactionsAndPagination -count=1
```

Sediakan database khusus pengujian dengan izin membuat dan menghapus tabel.

## Shield (Auth, Role & Permission)

Panduan HTML terpadu GoIgniter, database, dan Shield tersedia di
[docs/index.html](./docs/index.html).

Fitur Shield mencakup password/session login, grup dan permission, verifikasi
email dan reset password, personal access token, TOTP MFA, serta login Google
dan OIDC. Jalankan `go run main.go migrate` sebelum mengaktifkan fitur.
Seluruh skema Auth/Shield—grup, permission, identity, token, dan MFA—berada
dalam satu migrasi, `migrations/002_create_auth_tables.sql`. Migrasi ini tidak
menghapus baris atau mengubah hash password di `users` dan menempatkan akun yang
sudah ada ke grup `user`. Migrasi belum dijalankan pada database aktif.

```go
auth := shield.NewService(appConfig.Auth, db)
if err := auth.AddUserToGroup(userID, "admin"); err != nil {
    return err
}
if err := auth.GrantPermissionToUser(userID, "users.edit"); err != nil {
    return err
}

allowed, err := auth.HasPermission(userID, "users.edit")
if err != nil {
    return err
}
groups, err := auth.UserGroups(userID)
if err != nil {
    return err
}
```

Rute autentikasi tersedia di `/login`, `/register`, `/logout`, dan `/api/me`.
`POST /users` membutuhkan permission `users.create`. Service juga menyediakan
`CreateGroup`, `CreatePermission`, `GrantPermissionToGroup`,
`RevokePermissionFromGroup`, `GrantPermissionToUser`,
`RevokePermissionFromUser`, `AddUserToGroup`, dan `RemoveUserFromGroup` untuk
pengelolaan akses oleh kode aplikasi yang sudah mengotorisasi administrator.
API superadmin untuk daftar/buat grup dan permission serta grant/revoke ada di
`/auth/groups`, `/auth/permissions`, `/auth/users/:id/groups`, dan
`/auth/users/:id/permissions`; perubahan permission grup memakai
`/auth/groups/permissions`. Semua route manajemen tersebut mewajibkan sesi
atau access token milik anggota grup `superadmin` dengan permission
`users.edit` (scope access token juga harus mencakup permission tersebut).
Reset password dan verifikasi email mengirimkan tautan melalui SMTP. Aktifkan
`auth.email_verification_required` untuk mewajibkan verifikasi; atur
`auth.smtp_host`, `auth.smtp_port`, `auth.smtp_from`, serta kredensial SMTP bila
server membutuhkannya. URL email dan OAuth memakai `app.baseURL`.

Access token dibuat lewat `POST /auth/tokens` (field `name`, `scopes`) dan hanya
nilai token yang baru dibuat dikembalikan sekali. Cabut dengan
`POST /auth/tokens/revoke` (field `token`). Kirim token sebagai
`Authorization: Bearer <token>`; filter `auth` menerima sesi atau bearer token,
sementara `session-auth` hanya menerima sesi browser.

Pengguna dapat membuka `/account/security` untuk enrollment, konfirmasi
authenticator, melihat recovery codes satu kali, atau menonaktifkan MFA.
Untuk MFA, buat key AES-256 dengan
`openssl rand -base64 32`, simpan di `auth.mfa_encryption_key`, lalu set
`auth.mfa_enabled=true`. Key harus tetap tersedia selama akun memiliki MFA
aktif. Enrollment tersedia melalui `POST /auth/mfa/enroll` dan
`POST /auth/mfa/confirm`; simpan recovery codes yang dikembalikan di lokasi
aman. Verifikasi TOTP mencegah pemakaian ulang kode pada time-step yang sama.
Google dan OIDC generik aktif hanya jika client ID/secret dan issuer dikonfigurasi.

MIT
