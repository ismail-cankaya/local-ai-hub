# ADR-0041: Tarayıcı kullanma

- **Durum:** Kabul edildi · **Tarih:** 2026-12-26

**Bağlam:** Asistan, `open_page` ile okunamayan ve tıklama isteyen sayfalarda iş yapabilsin. Model yanılabilir, sayfadaki yazı onu kandırabilir; hesaba girmek, ödemek ve bir şey göndermek kullanıcının işidir.
**Karar:**
- Bilgisayarda kurulu Chrome, yoksa Edge açılır; tarayıcı indirilmez. Her oturum yeni ve boş bir profille **görünür bir pencerede** başlar, kapanınca profil silinir. Kullanıcının kendi profiline dokunulmaz. Aynı anda tek oturum vardır; 15 dakika kullanılmazsa kapanır.
- Araçlar dört tanedir: aç, oku, tıkla, yaz. Kapalı gelirler ve yalnızca bilgisayarın sahibi kullanır. Aç, tıkla ve yaz `network` düzeyindedir (ADR-0028). Tıklarken ve yazarken model öğenin adını da verir; ad sayfadakiyle uyuşmazsa adım yapılmaz, böylece izin sorusunda görünen ad doğrudur. Her adımın ekran görüntüsü sohbette durur.
- **Giriş, ödeme ve gönderme yapılamaz; bunun için onay seçeneği de yoktur.** İki ayrı engel vardır:
  1. Servis öğeye bakar: parola, kart, tek kullanımlık kod alanı; giriş formundaki her alan; form gönderen ya da adı "öde, gönder, giriş yap" gibi olan düğme. Bunlarda durur ve adımı kullanıcıya bırakır.
  2. Tarayıcıdan çıkan istek durdurulur: GET, HEAD ve OPTIONS dışındaki istekler, pencerede gerçek bir insan tıklaması ya da tuşu olmadan geçmez. Modelin tıklaması tarayıcıda insan girdisi sayılmaz; sayfa bunu taklit edemez. WebSocket hep kapalıdır.
- Kullanıcı adımı pencerede kendisi yapar ve sohbete "devam" yazar.
- Bütün trafik servisteki küçük bir vekilden geçer; o yalnızca herkese açık adreslere bağlanır. Asistanın kendisi, ev ağı ve Tailscale açılamaz. İndirme kapalıdır.

**Elenen:** Playwright (ayrı tarayıcı ve Node indirir), kullanıcının açık tarayıcısı (bütün oturumları modele açılır), göndermeye onayla izin vermek (ne gönderildiği ekran görüntüsünden güvenle anlaşılmaz).
**Sonuç:** Veriyi POST ile çeken bazı siteler boş görünür. Bilgi değiştiren bir GET bağlantısı engellenemez; onu yalnızca düğmenin adı yakalayabilir. Penceredeki adım için bilgisayarın başında olmak gerekir.
