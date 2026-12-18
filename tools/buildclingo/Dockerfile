FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS build

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl git cmake ninja-build bison re2c python3 \
    && rm -rf /var/lib/apt/lists/*

ENV WASI_SDK_VERSION=35
ENV WASI_SDK_SHA256=92848e3c1e3ba924d88489232ab916af7e7ff143ae9dd5f0e437ee0ba4e88d72
ENV WASI_SDK_PATH=/opt/wasi-sdk
RUN mkdir -p /opt/wasi-sdk && \
    curl -fsSL -o /tmp/wasi-sdk.tar.gz "https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-${WASI_SDK_VERSION}/wasi-sdk-${WASI_SDK_VERSION}.0-x86_64-linux.tar.gz" && \
    echo "${WASI_SDK_SHA256}  /tmp/wasi-sdk.tar.gz" | sha256sum -c - && \
    tar -xzf /tmp/wasi-sdk.tar.gz --strip-components=1 -C /opt/wasi-sdk && \
    rm -f /tmp/wasi-sdk.tar.gz

WORKDIR /src
ENV CLINGO_TAG=v5.8.3
ENV CLINGO_COMMIT=2ef91640ed3355c3211e9995edecdb20b16b0e38
RUN git clone --depth 1 --branch "${CLINGO_TAG}" --recurse-submodules --shallow-submodules https://github.com/potassco/clingo.git && \
    test "$(git -C /src/clingo rev-parse HEAD)" = "${CLINGO_COMMIT}"

COPY exports.c /src/exports.c
COPY wasi_compat.h /src/wasi_compat.h

WORKDIR /src/build
RUN printf '%s\n' \
      '#!/bin/sh' \
      'for arg in "$@"; do' \
      '  if [ "$arg" = "-c" ]; then' \
      '    "${WASI_SDK_PATH}/bin/clang++" -fno-exceptions "$@" 2>/dev/null && exit 0' \
      '    exec "${WASI_SDK_PATH}/bin/clang++" -fwasm-exceptions -mllvm -wasm-use-legacy-eh=false "$@"' \
      '  fi' \
      'done' \
      'exec "${WASI_SDK_PATH}/bin/clang++" -fwasm-exceptions -mllvm -wasm-use-legacy-eh=false "$@"' \
      > /usr/local/bin/wasi-cxx && chmod +x /usr/local/bin/wasi-cxx && \
    TOOLCHAIN=$(ls ${WASI_SDK_PATH}/share/cmake/wasi-sdk*.cmake | head -n 1) && \
    cmake /src/clingo -G Ninja \
    -DCMAKE_TOOLCHAIN_FILE="$TOOLCHAIN" \
    -DCMAKE_CXX_COMPILER=/usr/local/bin/wasi-cxx \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_C_FLAGS="-O3" \
    -DCMAKE_CXX_FLAGS="-O3 -D_WASI_EMULATED_SIGNAL -D_WASI_EMULATED_PROCESS_CLOCKS -include /src/wasi_compat.h" \
    -DCMAKE_EXE_LINKER_FLAGS="-fwasm-exceptions -lunwind -lwasi-emulated-signal -lwasi-emulated-process-clocks" \
    -DCLINGO_BUILD_STATIC=ON \
    -DCLINGO_BUILD_SHARED=OFF \
    -DCLINGO_BUILD_WITH_PYTHON=OFF \
    -DCLINGO_BUILD_WITH_LUA=OFF \
    -DCLINGO_BUILD_APPS=OFF \
    -DCLINGO_BUILD_TESTS=OFF \
    -DCLINGO_BUILD_EXAMPLES=OFF \
    -DCLASP_BUILD_WITH_THREADS=OFF \
    && ninja libclingo

RUN mkdir -p /out && \
    ${WASI_SDK_PATH}/bin/clang++ \
    --sysroot=${WASI_SDK_PATH}/share/wasi-sysroot \
    --target=wasm32-wasip1 \
    -O3 -mexec-model=reactor \
    -fwasm-exceptions -mllvm -wasm-use-legacy-eh=false \
    -I/src/clingo/libclingo \
    /src/exports.c \
    /src/build/lib/libclingo.a \
    /src/build/lib/libgringo.a \
    /src/build/lib/libreify.a \
    /src/build/lib/libclasp.a \
    /src/build/lib/libpotassco.a \
    -lunwind -lwasi-emulated-signal -lwasi-emulated-process-clocks \
    -Wl,--gc-sections -Wl,--strip-all \
    -Wl,--export=arclint_malloc \
    -Wl,--export=arclint_free \
    -Wl,--export=clingo_version \
    -Wl,--export=clingo_control_new \
    -Wl,--export=clingo_control_free \
    -Wl,--export=clingo_control_add \
    -Wl,--export=clingo_control_ground \
    -Wl,--export=clingo_control_configuration \
    -Wl,--export=clingo_configuration_root \
    -Wl,--export=clingo_configuration_map_at \
    -Wl,--export=clingo_configuration_value_set \
    -Wl,--export=clingo_control_solve \
    -Wl,--export=clingo_solve_handle_resume \
    -Wl,--export=clingo_solve_handle_model \
    -Wl,--export=clingo_solve_handle_get \
    -Wl,--export=clingo_solve_handle_close \
    -Wl,--export=clingo_model_symbols_size \
    -Wl,--export=clingo_model_symbols \
    -Wl,--export=clingo_model_optimality_proven \
    -Wl,--export=clingo_symbol_to_string_size \
    -Wl,--export=clingo_symbol_to_string \
    -Wl,--export=clingo_control_symbolic_atoms \
    -Wl,--export=clingo_symbolic_atoms_find \
    -Wl,--export=clingo_symbolic_atoms_is_valid \
    -Wl,--export=clingo_symbolic_atoms_is_external \
    -Wl,--export=clingo_symbolic_atoms_literal \
    -Wl,--export=clingo_parse_term \
    -Wl,--export=clingo_control_assign_external \
    -Wl,--export=clingo_error_message \
    -o /out/clingo.wasm

FROM scratch AS export
COPY --from=build /out/clingo.wasm /clingo.wasm
