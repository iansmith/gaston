/* For the tcc-no-clear-cache entry.  tcc calls this only to run code it has
 * compiled in memory, which the workload never does. */
void stand_in_clear_cache(void *begin, void *end) { (void)begin; (void)end; }
