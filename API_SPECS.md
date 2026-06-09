## Полный сценарий ручной проверки

### Регистрация первого пользователя

```bash
curl -s -X POST http://localhost:8080/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"user1@example.com","username":"user1","password":"StrongPass123"}' | jq
```

### Логин и сохранение JWT

```bash
TOKEN=$(curl -s -X POST http://localhost:8080/login \
  -H 'Content-Type: application/json' \
  -d '{"login":"user1","password":"StrongPass123"}' | jq -r '.token')
echo "$TOKEN"
```

### Создание счета

```bash
ACCOUNT1=$(curl -s -X POST http://localhost:8080/accounts \
  -H "Authorization: Bearer $TOKEN" | jq -r '.id')
echo "$ACCOUNT1"
```

### Пополнение

```bash
curl -s -X POST "http://localhost:8080/accounts/$ACCOUNT1/deposit" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"amount":100000}' | jq
```

### Создание второго пользователя и счета

```bash
curl -s -X POST http://localhost:8080/register -H 'Content-Type: application/json' -d '{"email":"user2@example.com","username":"user2","password":"StrongPass123"}' | jq
TOKEN2=$(curl -s -X POST http://localhost:8080/login -H 'Content-Type: application/json' -d '{"login":"user2","password":"StrongPass123"}' | jq -r '.token')
ACCOUNT2=$(curl -s -X POST http://localhost:8080/accounts -H "Authorization: Bearer $TOKEN2" | jq -r '.id')
echo "$ACCOUNT2"
```

### Перевод

```bash
curl -s -X POST http://localhost:8080/transfer \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"FromAccountID\":$ACCOUNT1,\"ToAccountID\":$ACCOUNT2,\"Amount\":1500}" | jq
```

### Выпуск карты

```bash
CARD=$(curl -s -X POST http://localhost:8080/cards \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"AccountID\":$ACCOUNT1}")
echo "$CARD" | jq
CARD_ID=$(echo "$CARD" | jq -r '.card.id')
```

### Просмотр карт

```bash
curl -s http://localhost:8080/cards -H "Authorization: Bearer $TOKEN" | jq
```

### Оплата картой

```bash
curl -s -X POST "http://localhost:8080/cards/$CARD_ID/pay" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"amount":500}' | jq
```

### Получение ставки ЦБ + маржи банка

```bash
curl -s http://localhost:8080/cbr/rate -H "Authorization: Bearer $TOKEN" | jq
```

### Оформление кредита

```bash
CREDIT=$(curl -s -X POST http://localhost:8080/credits \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"AccountID\":$ACCOUNT1,\"Principal\":120000,\"Months\":12}")
echo "$CREDIT" | jq
CREDIT_ID=$(echo "$CREDIT" | jq -r '.credit_id')
```

### График платежей

```bash
curl -s "http://localhost:8080/credits/$CREDIT_ID/schedule" -H "Authorization: Bearer $TOKEN" | jq
```

### Аналитика

```bash
curl -s http://localhost:8080/analytics -H "Authorization: Bearer $TOKEN" | jq
```

### Прогноз на 90 дней

```bash
curl -s "http://localhost:8080/accounts/$ACCOUNT1/predict?days=90" -H "Authorization: Bearer $TOKEN" | jq
```

