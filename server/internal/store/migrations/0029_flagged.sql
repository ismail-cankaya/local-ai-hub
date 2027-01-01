-- Belgelerde bulunup modele verilmeyen, asistana yazılmış cümleler (ADR-0046); JSON dizisi.
ALTER TABLE messages ADD COLUMN flagged TEXT NOT NULL DEFAULT '[]';
