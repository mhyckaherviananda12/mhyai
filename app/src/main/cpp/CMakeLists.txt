# Mesin suara yang meniru dari satu rekaman. Sumbernya ZONOS3-Mini dari Zyphra (kode MIT, model Apache 2.0) di atas ggml (MIT),
# diambil ci/bangun-suara.sh pada versi yang dikunci. Yang dipakai hanya bagian pembuat suaranya, tanpa server.
cmake_minimum_required(VERSION 3.18)
project(suara C CXX)

set(CMAKE_C_STANDARD 11)
set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)
set(CMAKE_CXX_VISIBILITY_PRESET hidden)
set(CMAKE_C_VISIBILITY_PRESET hidden)

set(ZONOS "" CACHE PATH "Folder ZONOS3-Mini")
set(NAMA suara CACHE STRING "Nama pustaka")
set(Z ${ZONOS}/servers/ggml)

foreach(x BUILD_TESTS BUILD_EXAMPLES NATIVE OPENMP LLAMAFILE)
    set(GGML_${x} OFF CACHE BOOL "" FORCE)
endforeach()
set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)
add_subdirectory(${Z}/ggml ${CMAKE_BINARY_DIR}/ggml EXCLUDE_FROM_ALL)

# Sama dengan zonos3_embed_json di CMakeLists aslinya.
function(tanam source symbol header)
    file(READ ${source} hex HEX)
    string(LENGTH "${hex}" hex_len)
    math(EXPR ZONOS3_EMBED_LEN "${hex_len} / 2")
    string(REGEX REPLACE "([0-9a-f][0-9a-f])" "0x\\1," ZONOS3_EMBED_BYTES "${hex}")
    set(ZONOS3_EMBED_SOURCE ${header})
    set(ZONOS3_EMBED_SYMBOL ${symbol})
    configure_file(${Z}/src/embed-json.h.in ${CMAKE_BINARY_DIR}/generated/${header} @ONLY)
endfunction()
set(R ${ZONOS}/model/src/zonos3/registries)
tanam(${R}/languages.json zonos3_languages_json zonos3-languages-json.h)
tanam(${R}/generation.json zonos3_generation_json zonos3-generation-json.h)
tanam(${R}/short_text.json zonos3_short_text_json zonos3-short-text-json.h)

set(S ${Z}/src)
add_library(${NAMA} SHARED suara.cpp
    ${S}/zonos3-text.cpp ${S}/zonos3.cpp ${S}/zonos3-graph.cpp ${S}/zonos3-sampler.cpp ${S}/zonos3-prompt.cpp
    ${S}/zonos3-tokenizer.cpp ${S}/zonos3-steer.cpp ${S}/zonos3-languages.cpp ${S}/zonos3-generation.cpp
    ${S}/zonos3-phonemes.cpp ${S}/zonos3-laci.cpp ${S}/zonos3-span-follow.cpp ${S}/zonos3-short-text.cpp
    ${S}/zonos3-accent.cpp ${S}/zonos3-edit.cpp ${S}/zac.cpp ${S}/spk-encoder.cpp
    ${Z}/vendor/lmdb/mdb.c ${Z}/vendor/lmdb/midl.c)
target_include_directories(${NAMA} PRIVATE ${S} ${Z}/vendor ${Z}/vendor/lmdb ${CMAKE_BINARY_DIR}/generated)
find_package(Threads REQUIRED)
target_link_libraries(${NAMA} PRIVATE ggml Threads::Threads ${CMAKE_DL_LIBS})
if(ANDROID)
    target_link_libraries(${NAMA} PRIVATE log)
    target_link_options(${NAMA} PRIVATE -Wl,-z,max-page-size=16384 -Wl,--gc-sections -Wl,-s)
endif()
