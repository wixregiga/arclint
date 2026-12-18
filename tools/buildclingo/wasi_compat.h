#ifndef ARCLINT_WASI_COMPAT_H
#define ARCLINT_WASI_COMPAT_H
#ifdef __wasi__
static inline unsigned int alarm(unsigned int seconds) {
    (void)seconds;
    return 0;
}
#endif
#endif
