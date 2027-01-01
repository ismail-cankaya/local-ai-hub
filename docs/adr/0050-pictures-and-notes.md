# ADR-0050: Belgede görsel ve konuşmacı notu

- **Durum:** Kabul edildi · **Tarih:** 2027-01-01 · ADR-0042'yi tamamlar

**Bağlam:** Word, PDF ve sunum çıktısında görselin yalnızca açıklaması kalıyor, sunumda konuşmacı notu bulunmuyordu. Belge düz Markdown kalmalı; model de kullanıcı da elle yazabilmeli.
**Karar:**
- Görsel, servisin kendi adresiyle yazılır: `![açıklama](/api/v1/images/<kimlik>)`. Yalnızca dosyayı indiren kişinin görselleri gömülür. Başka adresten hiçbir şey indirilmez, yerine açıklaması kalır. Bir belgede en çok 60 görsel olur.
- Belgenin herhangi bir sürümünde geçen görsel, galeriden silinse de temizlikte silinmez; belge silinince gider.
- Sunumda görsel tek başınaysa slaydı kaplar, kısa yazıyla birlikteyse sağına yerleşir. Yazı sığmazsa aynı başlıkla sonraki slayda geçer.
- `> Konuşmacı notu:` ya da `> Speaker note:` ile başlayan alıntı slayta değil, slaydın notlarına gider. Word ve PDF'de alıntı olarak kalır. Yalnızca "Not:" bu işi görmez; sıradan uyarılar slayttan kaybolmasın.

**Elenen:** Görseli Markdown'a base64 gömmek (düzenlenemez, modelin bağlamını doldurur), web'den görsel indirmek (adres takibi ve iç ağa istek riski).
**Sonuç:** Belge başka bilgisayara Markdown olarak taşınırsa görseller gitmez; Word, PDF ya da sunum olarak indirilmelidir.
