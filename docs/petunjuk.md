
# Pembuatan MyFlow
nama aplikasinya myflow, yaitu aplikasi dekstop kolaborasi dengan ai dalam proses planing, desain, development (debuging), deployemnt pembuatan aplikasi. 
target umumnya bisa di pergunakan masyarakat umum.

## Ruang Lingkup Masalah
- perbedaan bahasa dan pemahaman bahasa antara ai dan manusia terlebih lagi untuk manusia yang native tidak menggunakan bahasa inggris sering menjadi pemicu bug atau deviasi tujuan yang ingin di capai.
- flow aplikasi yang tidak umum, custom atau spesifik mengikuti pola kerja sebagian cutomer menimbulkan deviasi bahkan kegagalan pencapaian tujuan yang di harapkan. 

## tujuan pengembangan
- membuat aplikasi yang bisa menjadi pusat rujukan untuk ai dan developer dalam mengembangkan aplikasi.
- tempat antara ai dan developer memiliki satu persepsi asumsi dan visi (gambaran aplikasi) dari flow, tujuan, fungsi, hasil, proses bagian paling umum hingga paling spesifik (contoh: tombol di halaman ini fungsinya untuk apa, akan bagaimana, kalau di klik jadinya bagaimana dan sebagainya).

## Output
- dokumen Arsitektur,
- design sistem
- frontend / ui design
- PRD super detail sehingga ai model 16B bisa mengerjakan tanpa ada error dan bug.


## On my Mine
- aplikasi desktop
- Auth user: tengku pass: password
- dashboard dengan sidebar menu: 
1. dashboard, 
2. The Idea = halaman yang isinya empat textarea untuk empat pertanyaan dasar yaitu: Apa ide kamu / Mau buat apa?, masalah yang di hadapi, solusi yang di inginkan, gambaran hasilnya seperti apa?. 
3. Diskusi arsitektur (di sini itu seperti chating / ngobrol dengan ai,), 
4. pembuatan desain sistem (disini membuat desain sistem seperti style, tapilan, css, framewarok, komponen dll. ada visualisasi dalam bentuk kanvas atau render hasil desain yang bila di klik nanti akan membuka popup, baloon atau dropdown informasi tag atau komponen yang di klik, kemudian di bagian bawah ada kolom textarea yang di isi instruksi jika ada perubahan), 
5. desain UI / UX aplikasi (ini adalah sesi pembuatan frontend, hampir sama seperti di pembuatan desain sistem tapi di sini nanti informasin dan instruksinya akan lebih kompleks karen disini juga desai UX aplikasi)
6. proses menyambungkan UI dengan backend. tampilannya sama seperti nomer 5 berupa render frontend saat di klik di halaman, tabel, dropdown, tombol dan yang lain, akan membuka drawser informasi bagian yang di klik tersebut, contoh klik halaman produk, di dwower nanti muncul route-nya apa, tabelnya apa dll.

- dan aku ingin nomer 5 dan 6 itu juga bisa di pergunakan untuk debuging.
- intinya seperti ai agent custome lah.
