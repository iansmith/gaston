__attribute__((warn_unused_result)) int f(void); [[nodiscard]] int g(void);
static void u1(void){ f(); g(); }
static inline void u2(void){ f(); g(); }
inline void u3(void){ f(); g(); }
extern inline __attribute__((gnu_inline)) void u4(void){ f(); g(); }
static void u5(void){ f(); g(); }
static void u6(void){ u5(); }
static void u7(void){ f(); g(); } void r7(void){ if (0) u7(); }
static void u8(void){ f(); g(); } void r8(void){ return; u8(); }
static void u9(void){ f(); g(); } int r9 = sizeof(&u9);
static inline void ua(void){ f(); g(); } void ra(void){ ua(); }
inline void ub(void){ f(); g(); } void rb(void){ ub(); }
static __attribute__((used)) void uc(void){ f(); g(); }
