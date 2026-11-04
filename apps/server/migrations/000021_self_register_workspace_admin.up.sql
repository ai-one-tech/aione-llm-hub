-- 自助注册用户是自己个人空间的管理员（此前默认为 member）：
-- 仅处理「自助注册用户 + 其以自己用户名创建的空间」。
UPDATE workspace_member m SET role = 'admin'
FROM admin_user u, workspace w
WHERE m.user_id = u.id AND m.workspace_id = w.id
  AND u.created_by = 'self-register' AND w.created_by = u.username AND m.role <> 'admin';
