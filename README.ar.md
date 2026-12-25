# GoBoard

[English](README.md) | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | العربية

<div dir="rtl">

لوحة لإدارة خدمات البروكسي: يشتري المستخدمون الباقات ويحصلون على اشتراكاتهم، ويدير المسؤولون المستخدمين والطلبات والعُقد. تعمل العُقد ببرنامج [soga](https://github.com/vaxilu/soga) مع نوع اللوحة <span dir="ltr">`soga-v1`</span>. الميزات مستوحاة من [Xboard](https://github.com/cedar2025/Xboard) وأُعيد تنفيذها بلغة Go ومكتبة React.

## الميزات

- **فصل واجهة المستخدم عن واجهة الإدارة**: يُنشأ مسار لوحة الإدارة عشوائيًا، ويمكن أيضًا تخصيص نطاق مستقل لها
- **البروتوكولات**: VMess وVLESS وTrojan وShadowsocks وHysteria 2 وAnyTLS وMieru وSOCKS5، مع دعم REALITY والعُقد الفرعية ومعاملات احتساب البيانات حسب الوقت وقواعد التوجيه
- **11 صيغة اشتراك**: روابط المشاركة وClash Meta وClash وStash وsing-box وShadowrocket وQuantumult X وLoon وSurge وSurfboard وSIP008، مع قوالب قابلة للتعديل
- **المبيعات**: الباقات والطلبات والقسائم وبطاقات الهدايا وعمولات الدعوة وسحبها
- **الدفع**: EPay وAlipay (الدفع وجهًا لوجه) وBTCPay وCoinPayments وMGate
- **الدعم**: التذاكر والإعلانات وقاعدة المعرفة وتذكيرات البريد الإلكتروني وبوت Telegram
- **الواجهة**: تعمل على الهواتف وتدعم الوضع الداكن. واجهة المستخدم متاحة بالإنجليزية والصينية المبسطة والصينية التقليدية واليابانية والكورية والفيتنامية والروسية والفارسية، وواجهة الإدارة بالإنجليزية والصينية المبسطة والروسية. لا تتوفر واجهة باللغة العربية حاليًا

## المتطلبات

- نظام Linux يستخدم systemd، بمعمارية amd64 أو arm64
- قاعدة بيانات MySQL 8.0.19 أو أحدث
- خادم nginx أو أي وكيل عكسي آخر يوفّر HTTPS
- خادم واحد على الأقل يعمل عليه soga كعقدة

## التوثيق

للتثبيت والإعداد والتحديث والنسخ الاحتياطي، راجع [توثيق GoBoard](https://www.yougotme.cc/ar/goboard/).

## البناء من المصدر

تحتاج إلى Go 1.27.5 أو أحدث، وNode.js 22.22 أو أحدث، وpnpm 11.

<div dir="ltr">

```bash
git clone https://github.com/vaxilu/GoBoard.git
cd GoBoard/front
pnpm install --frozen-lockfile
pnpm build
cd ../backend
CGO_ENABLED=0 go build -trimpath -o ../goboard ./cmd/goboard
cd ..
mkdir -p web
cp -r front/apps/user/dist web/user
cp -r front/apps/admin/dist web/admin
```

</div>

عند تشغيل البرنامج، اضبط <span dir="ltr">`GOBOARD_WEB_DIR`</span> على المسار المطلق للمجلد <span dir="ltr">`web`</span>.

## الترخيص

يُنشر المشروع برخصة [MIT](LICENSE).

</div>
