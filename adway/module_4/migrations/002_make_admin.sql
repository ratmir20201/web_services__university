UPDATE users SET role = 'ADMIN' WHERE username = :'username';
SELECT id, username, email, role FROM users WHERE username = :'username';
