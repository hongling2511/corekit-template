# 升级数据库前的检查

## 00007：用户名唯一

迁移 `00007` 起，用户名不能重复，忽略大小写（`Ada` 与 `ada` 是同一个名字，`jose` 与 `josé` 不是），由唯一索引 `uq_users_name` 保证。用了已有的名字时，`POST /users`、`PUT /users/{id}` 答 409 和 `110004`，`create-user` 以非零退出码失败。

已有重名的数据库上，这份迁移会失败，报错里有 `uq_users_name`，数据不变；它不会替你改名或删除用户。升级前先查重名，结果里有名字和用户 ID：

```sql
-- MySQL（索引需要 8.0.13 以上）
SELECT LOWER(name) COLLATE utf8mb4_0900_bin AS n, COUNT(*), GROUP_CONCAT(id ORDER BY id) FROM users GROUP BY n HAVING COUNT(*) > 1;
-- PostgreSQL
SELECT lower(name) AS n, COUNT(*), string_agg(id::text, ',' ORDER BY id) FROM users GROUP BY n HAVING COUNT(*) > 1;
```

每个名字只留一个用户，其余的改名或删除（`PUT`、`DELETE /users/{id}`；删除用户会一并删除其密钥），直到查询没有结果，再运行 `migrate`。

PostgreSQL 上哪些字母算有大小写，取决于数据库的 locale；`C` 只认 a 到 z。
