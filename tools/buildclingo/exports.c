#include <stdlib.h>
#include <clingo.h>

#ifdef __cplusplus
extern "C" {
#endif

void *arclint_malloc(size_t n) { return malloc(n); }
void arclint_free(void *p) { free(p); }

#ifdef __cplusplus
}
#endif
