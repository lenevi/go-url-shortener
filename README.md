# Сервис сокращения URL

HTTP-сервис на Go. Он создаёт короткие ссылки, перенаправляет по ним и показывает историю текущего пользователя. Ссылки и ключ подписи cookie хранятся в памяти процесса. После перезапуска ссылки и история очищаются, а сервис выдаёт новые cookie.

## Запуск и проверка

Нужен Go 1.22 или новее. Выполните команды из каталога, в котором находится `go.mod`.

```sh
go test ./...
go run ./cmd/shortener
```

Сервис доступен по адресу `http://localhost:8080`. Используйте этот же адрес во всех запросах с cookie.

## API

| Метод и путь | Результат |
| --- | --- |
| `POST /api/shorten` | Принимает JSON с полем `url` и возвращает `201 Created` с полем `result`. Поддерживает абсолютные ссылки HTTP и HTTPS. |
| `GET /{id}` | Возвращает `307 Temporary Redirect` с исходным URL в заголовке `Location` или `404 Not Found` для неизвестной ссылки. |
| `GET /api/user/urls` | Возвращает `200 OK` с массивом объектов `short_url` и `original_url`, `204 No Content` для пустой истории или `401 Unauthorized` при пустой либо структурно некорректной cookie. |

Сервис определяет пользователя по cookie `user_id` с подписью HMAC-SHA256. При сокращении ссылки сервис выдаёт новую cookie, если текущая отсутствует или не прошла проверку. При запросе истории отсутствующая cookie или неверная подпись приводят к выдаче новой cookie и ответу `204 No Content`.

## Пример

Сохраните следующий JSON в файл `request.json`.

```json
{"url":"https://example.com/some/long/path"}
```

Создайте короткую ссылку и сохраните cookie. Затем запросите историю с той же cookie. В Windows PowerShell используйте `curl.exe` вместо `curl`.

```sh
curl -i -c cookies.txt -H "Content-Type: application/json" --data-binary "@request.json" http://localhost:8080/api/shorten
curl -i -b cookies.txt http://localhost:8080/api/user/urls
```

Посмотрите заголовок `Location` в ответе на короткую ссылку. Подставьте значение `result` из ответа сервиса.

```sh
curl -i http://localhost:8080/1
```
