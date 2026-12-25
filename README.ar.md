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

## التثبيت

نفّذ الأوامر التالية بصلاحيات root.

### 1. إنشاء قاعدة البيانات

استبدل <span dir="ltr">`your-password`</span> بكلمة مرور من اختيارك.

<div dir="ltr">

```sql
CREATE DATABASE goboard CHARACTER SET utf8mb4;
CREATE USER 'goboard'@'localhost' IDENTIFIED BY 'your-password';
GRANT ALL ON goboard.* TO 'goboard'@'localhost';
```

</div>

### 2. تنزيل GoBoard

على خوادم arm64، استبدل <span dir="ltr">`amd64`</span> بـ <span dir="ltr">`arm64`</span>.

<div dir="ltr">

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz | tar -xz -C /usr/local
useradd --system --shell /usr/sbin/nologin goboard
install -D -o root -g goboard -m 640 /usr/local/goboard/goboard.env /etc/goboard/goboard.env
cp /usr/local/goboard/goboard.service /etc/systemd/system/
```

</div>

### 3. تعديل الإعدادات

افتح الملف <span dir="ltr">`/etc/goboard/goboard.env`</span> واضبط هاتين القيمتين على الأقل:

- المتغير <span dir="ltr">`GOBOARD_JWT_SECRET`</span>: أنشئ قيمته بالأمر <span dir="ltr">`openssl rand -hex 32`</span>
- المتغير <span dir="ltr">`GOBOARD_DSN`</span>: استبدل <span dir="ltr">`password`</span> بكلمة مرور قاعدة البيانات من الخطوة 1

### 4. تشغيل الخدمة

استبدل <span dir="ltr">`admin@example.com`</span> ببريدك الإلكتروني.

<div dir="ltr">

```bash
systemctl daemon-reload
systemctl enable --now goboard
set -a; . /etc/goboard/goboard.env; set +a
/usr/local/goboard/goboard create-admin admin@example.com
/usr/local/goboard/goboard admin-path
```

</div>

يعرض آخر أمرين كلمة مرور المسؤول (بعد <span dir="ltr">`密码：`</span>) ومسار لوحة الإدارة.

### 5. إعداد HTTPS

يستمع GoBoard على المنفذ 8080 من الجهاز المحلي فقط، لذلك ضع nginx أمامه:

<div dir="ltr">

```nginx
server {
    listen 443 ssl;
    server_name www.example.com;
    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    gzip on;
    gzip_types application/json application/javascript text/javascript text/css image/svg+xml;
    client_max_body_size 16m;

    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

    location / { proxy_pass http://127.0.0.1:8080; }
    # These URLs contain tokens, keep them out of the logs
    location ~ "^/(soga/config/|api/v1/admin/|[A-Za-z0-9_-]+/[0-9a-f]{32}(/|$))" {
        proxy_pass http://127.0.0.1:8080;
        access_log off;
        error_log /dev/null crit;
    }
}
```

</div>

عنوان واجهة المستخدم هو <span dir="ltr">`https://www.example.com/`</span>، وعنوان لوحة الإدارة هو <span dir="ltr">`https://www.example.com/<admin path>/`</span>.

## الإعداد الأول

الأسماء التالية كما تظهر في الواجهة الإنجليزية. سجّل الدخول إلى لوحة الإدارة ثم أكمل الخطوات بالترتيب:

1. صفحة **Settings → Site**: املأ الحقل **User site URL**، فهو مستخدم في ربط العُقد والبريد الإلكتروني وإشعارات الدفع. التسجيل مغلق افتراضيًا، فعّل **Allow registration** عند الحاجة.
2. صفحة **Groups**: أنشئ مجموعة. تحدد المجموعة العُقد التي يمكن للمستخدم استعمالها.
3. صفحة **Nodes**: أنشئ عقدة واختر مجموعاتها، ثم افتح تفاصيل العقدة وانسخ أمر التثبيت ونفّذه على خادم العقدة.
4. صفحة **Plans**: أنشئ باقة واختر المجموعة التي ينتمي إليها مشتروها.
5. صفحة **Payment methods**: أضف طريقة دفع ليتمكن المستخدمون من الدفع.

لتشغيل عدة عُقد على خادم واحد، أنشئ جهازًا في صفحة **Machines**. يتطلب ذلك soga 3.0 أو أحدث.

## متغيرات الإعداد

إعدادات بدء التشغيل هي متغيرات بيئة في الملف <span dir="ltr">`/etc/goboard/goboard.env`</span>. أعد تشغيل الخدمة بعد تعديلها. تُضبط بقية الإعدادات من لوحة الإدارة.

| المتغير | القيمة الافتراضية | الوصف |
|---|---|---|
| <span dir="ltr">`GOBOARD_LISTEN`</span> | <span dir="ltr">`127.0.0.1:8080`</span> | عنوان الاستماع. لا تجعله متاحًا على الإنترنت |
| <span dir="ltr">`GOBOARD_JWT_SECRET`</span> | لا يوجد، مطلوب | مفتاح توقيع رموز تسجيل الدخول، بطول 32 بايت على الأقل |
| <span dir="ltr">`GOBOARD_DSN`</span> | لا يوجد، مطلوب | سلسلة الاتصال بقاعدة MySQL |
| <span dir="ltr">`GOBOARD_DB_MAX_CONNS`</span> | <span dir="ltr">`20`</span> | الحد الأقصى لعدد الاتصالات بقاعدة البيانات |
| <span dir="ltr">`GOBOARD_AMQP_URL`</span> | فارغ | عنوان RabbitMQ 4. مفيد عندما ترسل عُقد كثيرة بيانات الاستهلاك في اللحظة نفسها. إذا تُرك فارغًا تُكتب البيانات مباشرة في قاعدة البيانات |
| <span dir="ltr">`GOBOARD_TRUSTED_PROXIES`</span> | <span dir="ltr">`127.0.0.1,::1`</span> | عناوين IP أو الشبكات الفرعية للوكيل العكسي، مفصولة بفواصل. مطلوب إذا كان الوكيل على جهاز آخر |
| <span dir="ltr">`GOBOARD_BACKUP_DIR`</span> | فارغ | مجلد النسخ الاحتياطي. لا يمكن إنشاء نسخ احتياطية إذا كان فارغًا |
| <span dir="ltr">`GOBOARD_MYSQLDUMP`</span> | <span dir="ltr">`mysqldump`</span> | مسار <span dir="ltr">`mysqldump`</span>، ويجب أن يكون من إصدار MySQL 8 |
| <span dir="ltr">`GOBOARD_WEB_DIR`</span> | مضبوط في الحزمة | مجلد ملفات صفحات الويب |

تتبع إعادة ضبط البيانات والإحصاءات اليومية والنسخ الاحتياطي التلقائي المنطقة الزمنية للخادم.

## النسخ الاحتياطي والاستعادة

يحتاج النسخ الاحتياطي إلى أداة <span dir="ltr">`mysqldump`</span> من عميل MySQL 8، ولا تعمل نسخة MariaDB. اضبط مجلد النسخ الاحتياطي أولًا:

<div dir="ltr">

```bash
install -d -o goboard -g goboard -m 700 /var/backups/goboard
sed -i 's|^GOBOARD_BACKUP_DIR=.*|GOBOARD_BACKUP_DIR=/var/backups/goboard|' /etc/goboard/goboard.env
systemctl restart goboard
```

</div>

بعد ذلك فعّل النسخ الاحتياطي اليومي من **Settings → Backup**، ويمكنك هناك أيضًا إعداد الرفع إلى تخزين متوافق مع S3. لإنشاء نسخة فورًا، استخدم صفحة **Database backups** أو نفّذ:

<div dir="ltr">

```bash
sudo -u goboard sh -c 'set -a; . /etc/goboard/goboard.env; set +a; /usr/local/goboard/goboard backup'
```

</div>

> [!WARNING]
> تحتوي ملفات النسخ الاحتياطي على جميع بيانات المستخدمين والمفاتيح كنص صريح. احفظها في مكان آمن ولا تشاركها.

للاستعادة، استورد النسخة إلى قاعدة بيانات جديدة واترك القاعدة الأصلية كما هي. استبدل <span dir="ltr">`<file>`</span> باسم ملف النسخة الاحتياطية:

<div dir="ltr">

```bash
systemctl stop goboard
mysql -u root -p -e "CREATE DATABASE goboard_restored CHARACTER SET utf8mb4; GRANT ALL ON goboard_restored.* TO 'goboard'@'localhost'"
gunzip -c /var/backups/goboard/<file>.sql.gz | mysql -u root -p --default-character-set=utf8mb4 goboard_restored
```

</div>

بعد ذلك غيّر اسم قاعدة البيانات في <span dir="ltr">`GOBOARD_DSN`</span> إلى <span dir="ltr">`goboard_restored`</span> ونفّذ <span dir="ltr">`systemctl start goboard`</span>. لا تتضمن القاعدة المستعادة البيانات المسجلة بعد إنشاء النسخة، بما فيها المدفوعات المستلمة.

## التحديث

أنشئ نسخة احتياطية من قاعدة البيانات أولًا. تُحدَّث الجداول تلقائيًا عند تشغيل الإصدار الجديد.

<div dir="ltr">

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz -o /tmp/goboard.tar.gz
systemctl stop goboard
rm -rf /usr/local/goboard
tar -xzf /tmp/goboard.tar.gz -C /usr/local
systemctl start goboard
```

</div>

## أوامر الصيانة

حمّل الإعدادات بالأمر <span dir="ltr">`set -a; . /etc/goboard/goboard.env; set +a`</span> قبل تنفيذ أي أمر. تظهر مخرجات الأوامر باللغة الصينية.

| الأمر | الوصف |
|---|---|
| <span dir="ltr">`goboard version`</span> | عرض الإصدار |
| <span dir="ltr">`goboard create-admin <email>`</span> | إنشاء مسؤول، أو إعادة تعيين كلمة مرور حساب موجود وجعله مسؤولًا |
| <span dir="ltr">`goboard admin-path`</span> | عرض مسار لوحة الإدارة |
| <span dir="ltr">`goboard reset-admin-path`</span> | إنشاء مسار جديد للوحة الإدارة وإلغاء نطاقها المستقل. يسري بعد إعادة التشغيل |
| <span dir="ltr">`goboard backup`</span> | إنشاء نسخة احتياطية فورًا. نفّذه بمستخدم الخدمة كما هو موضح أعلاه |
| <span dir="ltr">`goboard clear-users [--days 30]`</span> | حذف المستخدمين الذين مضى على تسجيلهم أكثر من 30 يومًا ولم يسجلوا الدخول قط وليست لديهم أي سجلات. يطلب التأكيد أولًا |
| <span dir="ltr">`goboard reset-subscriptions`</span> | استبدال روابط الاشتراك ومعرّفات UUID لجميع المستخدمين. يطلب التأكيد أولًا |

يوجد البرنامج في المسار <span dir="ltr">`/usr/local/goboard/goboard`</span>. لعرض السجلات نفّذ <span dir="ltr">`journalctl -u goboard -f`</span>.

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
