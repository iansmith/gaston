/* A member of the same archive that nothing needs: it is no part of the
   program, and what it refers to need not exist. */
int nobody_defines_this(void);
int never_linked(void) { return nobody_defines_this(); }
