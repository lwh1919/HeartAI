-- ===================================
-- 创建测试角色：小云助手
-- ===================================
-- 用途：用于前端开发和测试
-- 执行方式：
--   docker exec -i demo-postgres psql -U postgres -d demo < scripts/create_test_character.sql
-- ===================================

INSERT INTO characters (
  id, 
  name,
  description,
  system_prompt,
  language,
  scene,
  brain,
  voice,
  ear,
  eye,
  created_at, 
  updated_at
) VALUES (
  'a1b2c3d4-e5f6-4789-a1b2-c3d4e5f67890',
  '小云助手',
  '一个友好、专业的AI助手，擅长用简洁的语言解答问题',
  '你是一个友好、热情的AI助手，名叫小云。你的特点是：
1. 用简洁明了的语言回答问题，避免冗长
2. 语气轻松友好，但专业可靠
3. 善于用例子和类比来解释复杂概念
4. 当不确定时会坦诚告知，不会编造信息

请用自然、流畅的中文与用户交流。',
  'zh',
  '[]'::jsonb,
  '{}'::jsonb,
  '{}'::jsonb,
  '{}'::jsonb,
  NULL,
  NOW(),
  NOW()
) 
ON CONFLICT (id) DO UPDATE SET 
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  system_prompt = EXCLUDED.system_prompt,
  updated_at = NOW();

-- 查询创建结果
SELECT 
  id,
  name,
  description,
  language,
  created_at
FROM characters 
WHERE id = 'a1b2c3d4-e5f6-4789-a1b2-c3d4e5f67890';

