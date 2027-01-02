// Jembatan kecil dari Java (VoiceTwin) ke mesin suaranya. Pembuat ucapan dan pembaca suaranya dibuka bergantian,
// tidak pernah bersamaan, supaya memori yang dipakai kira-kira separuhnya.
#include <jni.h>

#include <algorithm>
#include <string>
#include <vector>

#include "ggml-cpu.h"
#include "spk-encoder.h"
#include "zac.h"
#include "zonos3.h"

#ifdef __ANDROID__
#include <android/log.h>
#define CATAT(...) __android_log_print(ANDROID_LOG_INFO, "suara", __VA_ARGS__)
#else
#define CATAT(...) (void) 0
#endif

namespace {
struct Pena {
    zonos3_model model;
};

void galat(JNIEnv * env, const std::string & pesan) {
    CATAT("%s", pesan.c_str());
    if (!env->ExceptionCheck()) env->ThrowNew(env->FindClass("java/io/IOException"), pesan.c_str());
}

std::string teks(JNIEnv * env, jstring s) {
    const char * c = env->GetStringUTFChars(s, nullptr);
    std::string out = c ? c : "";
    if (c) env->ReleaseStringUTFChars(s, c);
    return out;
}

std::vector<float> angka(JNIEnv * env, jfloatArray a) {
    std::vector<float> out((size_t) env->GetArrayLength(a));
    env->GetFloatArrayRegion(a, 0, (jsize) out.size(), out.data());
    return out;
}

jfloatArray kirim(JNIEnv * env, const std::vector<float> & v) {
    jfloatArray out = env->NewFloatArray((jsize) v.size());
    if (out) env->SetFloatArrayRegion(out, 0, (jsize) v.size(), v.data());
    return out;
}

void utas(ggml_backend_t backend, jint n) {
    if (backend && ggml_backend_is_cpu(backend)) ggml_backend_cpu_set_n_threads(backend, n);
}
}  // namespace

extern "C" {

// Ciri suara (192 angka) dari rekaman 16 kHz mono.
JNIEXPORT jfloatArray JNICALL Java_app_mhyai_VoiceTwin_learn(JNIEnv * env, jclass, jstring path, jfloatArray pcm, jint threads) {
    try {
        const std::vector<float> in = angka(env, pcm);
        std::vector<float> out;
        spk_model m;
        const bool ok = spk_load(m, teks(env, path).c_str(), false);
        if (ok) { utas(m.backend, threads); utas(m.backend_cpu, threads); }
        const bool made = ok && spk_embed(m, in.data(), (int64_t) in.size(), 16000, out);
        spk_free(m);
        if (!made) { galat(env, "Ciri suaranya gagal dibaca"); return nullptr; }
        return kirim(env, out);
    } catch (const std::exception & e) { galat(env, e.what()); return nullptr; }
}

JNIEXPORT jlong JNICALL Java_app_mhyai_VoiceTwin_openPen(JNIEnv * env, jclass, jstring path, jint threads) {
    Pena * p = new Pena();
    try {
        if (zonos3_model_load(p->model, teks(env, path).c_str(), false)) {
            utas(p->model.backend, threads);
            return (jlong) (intptr_t) p;
        }
        zonos3_model_free(p->model);
    } catch (const std::exception & e) { CATAT("%s", e.what()); }
    delete p;
    galat(env, "Mesin suaranya gagal dibuka");
    return 0;
}

JNIEXPORT void JNICALL Java_app_mhyai_VoiceTwin_closePen(JNIEnv *, jclass, jlong h) {
    Pena * p = (Pena *) (intptr_t) h;
    if (!p) return;
    zonos3_model_free(p->model);
    delete p;
}

// Satu ucapan dalam bentuk sandi. Isi pertama bingkai akhirnya (-1 bila tidak pernah selesai), lalu panjang sunyi
// pembukanya, lalu sandinya berurutan. Satu detik berisi 15 bingkai.
JNIEXPORT jintArray JNICALL Java_app_mhyai_VoiceTwin_write(JNIEnv * env, jclass, jlong h, jstring text, jfloatArray who, jfloat guide, jint seed, jint most) {
    try {
        Pena * p = (Pena *) (intptr_t) h;
        const std::vector<float> speaker = angka(env, who);
        if (speaker.size() != p->model.hp.speaker_dim) { galat(env, "Ciri suaranya tidak cocok"); return nullptr; }
        zonos3_prompt_options opt;
        opt.speaker_embedding = speaker.data();
        zonos3_prompt prompt;
        std::string why;
        if (!zonos3_build_prompt(p->model, teks(env, text), opt, prompt, &why)) { galat(env, why); return nullptr; }
        zonos3_sampling sp;
        sp.seed = (uint32_t) seed;
        std::vector<int32_t> codes = zonos3_prefill_codes(p->model, prompt), made;
        int end = -1;
        if (zonos3_generate(p->model, prompt, most, sp, guide, made, end) < 0) { galat(env, "Ucapannya gagal dibuat"); return nullptr; }
        codes.insert(codes.end(), made.begin(), made.end());
        jintArray out = env->NewIntArray((jsize) codes.size() + 2);
        if (!out) return nullptr;
        const jint head[2] = {end, prompt.prefill_frames};
        env->SetIntArrayRegion(out, 0, 2, head);
        env->SetIntArrayRegion(out, 2, (jsize) codes.size(), (const jint *) codes.data());
        return out;
    } catch (const std::exception & e) { galat(env, e.what()); return nullptr; }
}

JNIEXPORT jlong JNICALL Java_app_mhyai_VoiceTwin_openMouth(JNIEnv * env, jclass, jstring path, jint threads) {
    zac_model * m = new zac_model();
    try {
        if (zac_load(*m, teks(env, path).c_str(), false)) {
            utas(m->backend, threads);
            return (jlong) (intptr_t) m;
        }
        zac_free(*m);
    } catch (const std::exception & e) { CATAT("%s", e.what()); }
    delete m;
    galat(env, "Mesin suaranya gagal dibuka");
    return 0;
}

JNIEXPORT void JNICALL Java_app_mhyai_VoiceTwin_closeMouth(JNIEnv *, jclass, jlong h) {
    zac_model * m = (zac_model *) (intptr_t) h;
    if (!m) return;
    zac_free(*m);
    delete m;
}

// Sandi menjadi suara 44,1 kHz.
JNIEXPORT jfloatArray JNICALL Java_app_mhyai_VoiceTwin_speakOut(JNIEnv * env, jclass, jlong h, jintArray made) {
    try {
        zac_model & m = *(zac_model *) (intptr_t) h;
        std::vector<jint> in((size_t) env->GetArrayLength(made));
        env->GetIntArrayRegion(made, 0, (jsize) in.size(), in.data());
        const int width = m.n_codebooks, rows = (int) (in.size() - 2) / width;
        std::vector<float> out;
        if (rows <= width || !zac_decode(m, (const int32_t *) in.data() + 2, rows, width, in[0], out)) {
            galat(env, "Suaranya gagal dibaca");
            return nullptr;
        }
        out.erase(out.begin(), out.begin() + (long) std::min(out.size(), (size_t) in[1] * zac_samples_per_frame(m)));
        const float gain = zac_output_gain(m, -1);
        for (float & x : out) x *= gain;
        zonos3_soft_limit(out.data(), out.size());
        return kirim(env, out);
    } catch (const std::exception & e) { galat(env, e.what()); return nullptr; }
}
}
