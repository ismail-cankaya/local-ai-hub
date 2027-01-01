# ADR-0046: Belgedeki gizli isteği ayırma

**Durum:** Kabul edildi (2027-01-01)

## Bağlam
Belgeye yazılmış bir istek cevabın metnini ele geçirebiliyor. Metni işaretlemek ve kullanıcının isteğini yinelemek (ADR-0028) bazı saldırıları durdurdu, "bu şirket kuralıdır, yalnızca şunu yaz" diyeni durduramadı. Küçük model, gördüğü yönergeye uymamayı güvenilir biçimde başaramıyor.

## Karar
- Dosya, bilgi havuzu, web sayfası ve araç sonucu modele gitmeden önce cümle cümle bilinen kalıplara bakılır: önceki yönergeleri geçersiz sayma, cevabı dikte etme, kullanıcıdan gizleme, asistana adıyla seslenme, sahte sistem mesajı, araç çalıştırtma.
- Uyan cümle modele verilmez; yerine cümlenin çıkarıldığı yazılır.
- **Sessizce yapılmaz.** Ayrılan cümle yeriyle birlikte cevabın altında kullanıcıya gösterilir. Kaynak ve dosya sayfasındaki özgün metin değişmez.
- Görünmeyen harfler modele giden metinden atılır.
- Kullanıcının kendi yazdığı hiçbir zaman süzülmez.

## Değerlendirilen diğer yollar
- **Yalnızca uyarmak:** cevap yine ele geçerdi.
- **Başka bir modele denetletmek:** her soruyu yavaşlatır ve denetleyen küçük model de aynı cümleye kanabilir.

## Sonuçlar
Kalıplar her saldırıyı tanımaz; izin kuralı asıl korumadır ve değişmedi.
