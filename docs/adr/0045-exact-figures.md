# ADR-0045: Tablodaki hesabı kod yapar

**Durum:** Kabul edildi (2027-01-01)

## Bağlam
Gerçek modellerle denemede (6.5.2) iki model de küçük bir CSV'nin toplamını yanlış buldu. Python aracı doğru hesaplatıyor ama "Araçlar" kapalıyken yok, küçük model de onu çağırmayabiliyor.

## Karar
- Soruda ya da bulunan kaynaklarda tablo dosyası varsa servis, modele sormadan hesabı yapar: satır sayısı, her sayı sütununun toplamı, ortalaması, en azı ve en çoğu, yinelenen değerlere ve aylara göre döküm.
- Soruda geçen hücre değerleri ("Ankara", "nisan") süzgeç olur; uyan satırlar ayrıca hesaplanır ve süzgecin ne olduğu yazılır.
- Hesap numaralı kaynak olarak modele gider ve cevabın altında kullanıcıya görünür.
- Toplama kesirlerle yapılır; yuvarlama hatası olmaz.
- **Belirsizse hesaplanmaz.** Ondalık ayracı sütundan, dosyanın öteki sütunlarından ya da CSV ayracından anlaşılmıyorsa sütun atlanır ve nedeni yazılır.

## Değerlendirilen diğer yol
Modele sorgu yazdırıp onu çalıştırmak her tür soruyu karşılardı; ama fazladan bir model çağrısı ister ve sorgunun yanlış yazılması sessiz bir hatadır.
