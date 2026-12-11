# Job Radar

O‘zbekiston va Rossiyadagi **Go** va **PHP/Laravel** vakansiyalarini qidiradigan Telegram bot.

## Botdan foydalanish

1. Telegram botida `/start` buyrug‘ini yuboring.
2. **Go** yoki **PHP / Laravel** tugmasini bosing.
3. Davlatni tanlang. **O‘zbekiston** bo‘limida ofis, gibrid va masofaviy ishlar chiqadi. **Rossiya** bo‘limida faqat masofaviy ishlar chiqadi. Ayrim Rossiya e’lonlari ishni Rossiya hududidan bajarishni talab qiladi.

**Top kompaniyalar** orqali Uzum, Yandex, Ozon, Wildberries/RWB, Alif va boshqa kompaniyalarning Go va PHP e’lonlarini ko‘rish mumkin.

Bot avval tekshirilgan saytlar va topilgan vakansiyalar sonini yuboradi. Keyin har bir vakansiya alohida xabarda chiqadi. Xabarda kompaniya, dasturlash tili, joy, ish shakli, oylik, kontakt va **Manba** havolasi bor. Yetishmagan ma’lumot o‘rnida tire turadi. **Keyingi** tugmasi oxirgi xabarda chiqadi.

## Docker orqali ishga tushirish

1. Yangi o‘rnatishda `.env.example` faylidan `.env` nusxasini yarating. `BOT_TOKEN` ga @BotFather bergan tokenni, `HTTP_USER_AGENT` ga ilova nomi va aloqa manzilini yozing.
2. Loyiha papkasida botni ishga tushiring.

   ```sh
   docker compose up -d --build bot
   ```

3. Botga `/start` yuboring. Ko‘rsatilgan chat ID’ni `.env` dagi `OWNER_CHAT_ID` ga yozing.
4. Yangi sozlamani qo‘llang.

   ```sh
   docker compose up -d --force-recreate bot
   ```

Loglarni ko‘rish uchun `docker compose logs -f bot` buyrug‘idan foydalaning. Docker’siz ishga tushirish uchun Go 1.23.2 yoki yangiroq versiyada muhit sozlamalarini yuklang va `go run ./cmd/bot` buyrug‘ini ishga tushiring. Bitta token bilan bitta bot nusxasini ishlating.

## Vakansiya manbalari

Botdagi **Manbalar** tugmasi yoki `/sources` buyrug‘i sozlangan manbalarni ko‘rsatadi.

### 9 ta sayt

1. [hh.uz](https://hh.uz) — O‘zbekiston, jumladan Alif
2. [hh.ru](https://hh.ru) — Rossiyadagi masofaviy ishlar
3. [Habr Career](https://career.habr.com/vacancies)
4. [Uzum Careers](https://people.uzum.com/career/ru/vacancies)
5. [Yandex Jobs](https://yandex.ru/jobs/vacancies)
6. [Ozon Tech](https://ozon.tech/vacancies/)
7. [Wildberries / RWB Careers](https://career.rwb.ru/)
8. [EPAM Careers](https://www.epam.com/careers/job-listings)
9. [Exadel / Greenhouse](https://job-boards.greenhouse.io/exadelinc)

### 8 ta standart Telegram kanali

- @uzdev_jobs
- @tasdev
- @php_jobs_uz
- @golangjobsit
- @godevjob
- @Gollang_Jobs
- @phpdevjob
- @exadelglobal

### Qo‘shimcha sozlamalar

| Sozlama | Vazifasi |
| --- | --- |
| `TG_CHANNELS` | Vergul bilan ajratilgan Telegram kanallari |
| `TG_LOOKBACK_DAYS` | Telegram qidiruv oralig‘i. Standart 60 kun. `0` ochiq tarixning hammasini tekshiradi. |
| `HH_API_TOKEN` | HeadHunter API’ni yoqadi. Bot ochiq sayt sahifalari va RSS orqali ham qidira oladi. |
| `BRAVE_API_KEY` | LinkedIn Jobs’dagi indekslangan e’lonlar va tanilgan saytlarning havolalarini qidiradi. |

Natijalarning birinchi sahifasida LinkedIn Jobs qidiruvini ochadigan tugmalar bor. Qidiruv kalit so‘zi `golang` yoki `php`. Rossiya uchun LinkedIn’ning **Remote** filtri qo‘llanadi.

Telegram va LinkedIn indeksidan olingan, faolligi tasdiqlanmagan e’lonlar botda belgilab ko‘rsatiladi.

## Qidiruv tezligi va hisobot

- Bot manbalarni parallel tekshiradi. Bir vaqtning o‘zida jami 32 tagacha, har bir domen uchun 8 tagacha so‘rov ishlaydi. Docker Compose’da bot uchun CPU va RAM limiti belgilanmagan.
- Bir xil sayt so‘rovi 2 daqiqa qayta ishlatiladi. Birinchi Telegram qidiruvi kanal tarixini oladi, keyingi tekshiruvlar yangi postlarni qo‘shadi. Eski sahifalar har 6 soatda qayta tekshiriladi.
- Natija sahifalari 15 daqiqa saqlanadi. Hisobot Toshkent vaqti bilan **08:00**, **13:00** va **20:00** da yuboriladi. Birinchi tekshiruv boshlang‘ich hisobni yaratadi. Hisobot tarixi xotirada 30 kungacha turadi va restartda tozalanadi.

## Lokal tekshiruv

```sh
go test ./...
go vet ./...
go build ./...
```
