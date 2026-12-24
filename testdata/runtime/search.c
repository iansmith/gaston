/* <search.h>: the hash table, the tree, the linear searches and the queue. */
#define _GNU_SOURCE 1
#include <search.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static int by_string(const void *a, const void *b) {
    return strcmp(*(char *const *)a, *(char *const *)b);
}

static int by_int(const void *a, const void *b) {
    return *(const int *)a - *(const int *)b;
}

static void walk(const void *node, VISIT v, int depth) {
    (void)depth;
    if (v == postorder || v == leaf)
        printf(" %d", **(int *const *)node);
}

static int released;
static void release(void *key) {
    (void)key;
    released++;
}

struct node {
    struct node *next, *prev;
    int n;
};

int main(void) {
    static char *names[] = {"one", "two", "three", "four"};
    printf("hcreate %d\n", hcreate(16) != 0);
    for (int i = 0; i < 4; i++) {
        ENTRY e = {names[i], (void *)(long)(i + 1)};
        printf("enter %d\n", hsearch(e, ENTER) != 0);
    }
    ENTRY again = {"two", (void *)99};
    printf("kept %ld\n", (long)hsearch(again, ENTER)->data);
    ENTRY want = {"three", 0}, absent = {"five", 0};
    printf("find %ld %d\n", (long)hsearch(want, FIND)->data, hsearch(absent, FIND) == 0);
    hdestroy();

    struct hsearch_data table;
    memset(&table, 0, sizeof table);
    ENTRY *found = 0;
    printf("hcreate_r %d\n", hcreate_r(8, &table) != 0);
    printf("enter_r %d\n", hsearch_r(want, ENTER, &found, &table) != 0);
    int r = hsearch_r(want, FIND, &found, &table);
    printf("find_r %d %s\n", r != 0, found->key);
    hdestroy_r(&table);

    static int values[] = {50, 30, 70, 20, 40, 60, 80};
    void *root = 0;
    for (int i = 0; i < 7; i++)
        tsearch(&values[i], &root, by_int);
    int forty = 40, absent_int = 45;
    int **at = tfind(&forty, &root, by_int);
    printf("tfind %d %d\n", **at, tfind(&absent_int, &root, by_int) == 0);
    printf("walk");
    twalk(root, walk);
    printf("\n");
    printf("tdelete %d %d\n", tdelete(&values[1], &root, by_int) != 0, tdelete(&absent_int, &root, by_int) == 0);
    printf("walk");
    twalk(root, walk);
    printf("\n");
    tdestroy(root, release);
    printf("released %d\n", released);

    char *table2[8] = {"b", "a"};
    size_t n = 2;
    char *key = "a";
    char **hit = lfind(&key, table2, &n, sizeof *table2, by_string);
    printf("lfind %d\n", (int)(hit - table2));
    key = "z";
    printf("lfind %d\n", lfind(&key, table2, &n, sizeof *table2, by_string) == 0);
    hit = lsearch(&key, table2, &n, sizeof *table2, by_string);
    printf("lsearch %d %zu %s\n", (int)(hit - table2), n, table2[2]);
    lsearch(&key, table2, &n, sizeof *table2, by_string);
    printf("again %zu\n", n);

    struct node a = {0, 0, 1}, b = {0, 0, 2}, c = {0, 0, 3};
    insque(&a, 0);
    insque(&c, &a);
    insque(&b, &a);
    for (struct node *p = &a; p; p = p->next)
        printf("%d", p->n);
    printf(" %d\n", c.prev->n);
    remque(&b);
    for (struct node *p = &a; p; p = p->next)
        printf("%d", p->n);
    printf(" %d\n", c.prev->n);
    return 0;
}
