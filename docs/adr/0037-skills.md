# ADR-0037: Beceriler

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Aynı işi her seferinde uzun uzun anlatmak gerekiyor. Hazır istemler metni soru kutusuna yazar; işin nasıl yapılacağını ayrı tutmaz.
**Karar:**
- Beceri; ad, ne zaman kullanılacağı ve adımlardan oluşan bir metindir. Kod içermez, izin vermez; adımların istediği araçlar yine kendi iznini ister.
- Kullanıcı beceriyi soruyla birlikte seçer. Adımlar o soruya özel talimat olur ve soruyla birlikte kopyalanır: beceri sonradan değişse ya da silinse de eski soru aynı kalır.
- "Kendisi seçebilir" işaretli becerilerin adı ve açıklaması araçlar açıkken modele `use_skill` aracıyla gösterilir; adımlar ancak model isteyince bağlama girer.
- Kendiliğinden seçilebilen becerilerin tanımları toplam 1500 karakteri geçemez; 8192 jetonluk bağlam bunu gerektirir.

**Elenen:** Beceriye betik eklemek (izinleri deler), becerileri klasörden okumak (telefonla ve kullanıcı ayrımıyla uyuşmaz).
