PRAGMA busy_timeout=8000;
INSERT OR REPLACE INTO chats(jid,raw,name,at,unread,bot) VALUES('12036@g.us','12036@g.us','Kelas Contoh',strftime('%s','now'),0,strftime('%s','now'));
INSERT OR REPLACE INTO chats(jid,raw,name,at,unread) VALUES('628222@s.whatsapp.net','628222@s.whatsapp.net','Sari Contoh',strftime('%s','now')-600,1);
INSERT INTO msgs(chat,id,sender,who,at,kind,text) VALUES('628222@s.whatsapp.net','B1','628222@s.whatsapp.net','Sari Contoh',strftime('%s','now')-600,'teks','Kak, tugasnya sudah?');
INSERT INTO msgs(chat,id,sender,who,at,kind,text,cmd) VALUES('12036@g.us','A1','628333@s.whatsapp.net','Raka Contoh',strftime('%s','now')-500,'teks','!ai apa itu relay','ai');
INSERT INTO msgs(chat,id,sender,who,mine,bot,at,kind,text,quote,quotewho,quotetext,state) VALUES('12036@g.us','A2','628111@s.whatsapp.net','Kamu',1,1,strftime('%s','now')-490,'teks','Relay itu *sakelar* yang digerakkan listrik.','A1','Raka Contoh','!ai apa itu relay',2);
INSERT INTO msgs(chat,id,sender,who,at,kind,mime,size,w,h,file) VALUES('12036@g.us','A3','628222@s.whatsapp.net','Sari Contoh',strftime('%s','now')-300,'foto','image/png',200000,4,3,'fedcba9876543210fedcba9876543210.png');
INSERT INTO msgs(chat,id,sender,who,at,kind,mime,size,secs,file) VALUES('12036@g.us','A4','628222@s.whatsapp.net','Sari Contoh',strftime('%s','now')-200,'suara','audio/ogg; codecs=opus',9000,3,'0123456789abcdef0123456789abcdef.ogg');
INSERT INTO msgs(chat,id,sender,who,at,kind,name,mime,size) VALUES('12036@g.us','A5','628333@s.whatsapp.net','Raka Contoh',strftime('%s','now')-100,'berkas','Laporan.pdf','application/pdf',800000);
