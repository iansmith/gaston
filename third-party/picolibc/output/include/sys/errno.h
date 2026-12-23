/*
Copyright (c) 1982, 1986, 1993
The Regents of the University of California.  All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions
are met:
1. Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
2. Redistributions in binary form must reproduce the above copyright
notice, this list of conditions and the following disclaimer in the
documentation and/or other materials provided with the distribution.
3. Neither the name of the University nor the names of its contributors
may be used to endorse or promote products derived from this software
without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE REGENTS AND CONTRIBUTORS ``AS IS'' AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
ARE DISCLAIMED.  IN NO EVENT SHALL THE REGENTS OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS
OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT
LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY
OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF
SUCH DAMAGE.
 */
/* errno is not a global variable, because that would make using it
   non-reentrant.  Instead, its address is returned by the function
   __errno.  */

#ifndef _SYS_ERRNO_H_
#define _SYS_ERRNO_H_

extern int errno;
#define errno errno              /* satisfies #ifdef errno checks in picolibc */
#define __errno_r(ptr) (errno)
#define _REENT_ERRNO(r) (errno)

#define EPERM           1      /* Not owner */
#define ENOENT          2      /* No such file or directory */
#define ESRCH           3      /* No such process */
#define EINTR           4      /* Interrupted system call */
#define EIO             5      /* I/O error */
#define ENXIO           6      /* No such device or address */
#define E2BIG           7      /* Arg list too long */
#define ENOEXEC         8      /* Exec format error */
#define EBADF           9      /* Bad file number */
#define ECHILD          10     /* No children */
#define EAGAIN          11     /* No more processes */
#define ENOMEM          12     /* Not enough space */
#define EACCES          13     /* Permission denied */
#define EFAULT          14     /* Bad address */
#define ENOTBLK         15     /* Block device required */
#define EBUSY           16     /* Device or resource busy */
#define EEXIST          17     /* File exists */
#define EXDEV           18     /* Cross-device link */
#define ENODEV          19     /* No such device */
#define ENOTDIR         20     /* Not a directory */
#define EISDIR          21     /* Is a directory */
#define EINVAL          22     /* Invalid argument */
#define ENFILE          23     /* Too many open files in system */
#define EMFILE          24     /* File descriptor value too large */
#define ENOTTY          25     /* Not a character device */
#define ETXTBSY         26     /* Text file busy */
#define EFBIG           27     /* File too large */
#define ENOSPC          28     /* No space left on device */
#define ESPIPE          29     /* Illegal seek */
#define EROFS           30     /* Read-only file system */
#define EMLINK          31     /* Too many links */
#define EPIPE           32     /* Broken pipe */
#define EDOM            33     /* Mathematics argument out of domain of function */
#define ERANGE          34     /* Result too large */
#define ENOMSG          42     /* No message of desired type */
#define EIDRM           43     /* Identifier removed */
#define ECHRNG          44     /* Channel number out of range */
#define EL2NSYNC        45     /* Level 2 not synchronized */
#define EL3HLT          46     /* Level 3 halted */
#define EL3RST          47     /* Level 3 reset */
#define ELNRNG          48     /* Link number out of range */
#define EUNATCH         49     /* Protocol driver not attached */
#define ENOCSI          50     /* No CSI structure available */
#define EL2HLT          51     /* Level 2 halted */
#define EDEADLK         35     /* Deadlock */
#define ENOLCK          37     /* No lock */
#define EBADE           52     /* Invalid exchange */
#define EBADR           53     /* Invalid request descriptor */
#define EXFULL          54     /* Exchange full */
#define ENOANO          55     /* No anode */
#define EBADRQC         56     /* Invalid request code */
#define EBADSLT         57     /* Invalid slot */
#define EDEADLOCK       EDEADLK     /* File locking deadlock error */
#define EBFONT          59     /* Bad font file fmt */
#define ENOSTR          60     /* Not a stream */
#define ENODATA         61     /* No data (for no delay io) */
#define ETIME           62     /* Stream ioctl timeout */
#define ENOSR           63     /* No stream resources */
#define ENONET          64     /* Machine is not on the network */
#define ENOPKG          65     /* Package not installed */
#define EREMOTE         66     /* The object is remote */
#define ENOLINK         67     /* Virtual circuit is gone */
#define EADV            68     /* Advertise error */
#define ESRMNT          69     /* Srmount error */
#define ECOMM           70     /* Communication error on send */
#define EPROTO          71     /* Protocol error */
#define EMULTIHOP       72     /* Multihop attempted */
#define ELBIN           4097     /* Inode is remote (not really error) */
#define EDOTDOT         73     /* Cross mount point (not really error) */
#define EBADMSG         74     /* Bad message */
#define EFTYPE          4098     /* Inappropriate file type or format */
#define ENOTUNIQ        76     /* Given log. name not unique */
#define EBADFD          77     /* File descriptor in bad state */
#define EREMCHG         78     /* Remote address changed */
#define ELIBACC         79     /* Can't access a needed shared lib */
#define ELIBBAD         80     /* Accessing a corrupted shared lib */
#define ELIBSCN         81     /* .lib section in a.out corrupted */
#define ELIBMAX         82     /* Attempting to link in too many libs */
#define ELIBEXEC        83     /* Attempting to exec a shared library */
#define ENOSYS          38     /* Function not implemented */
#define ENOTEMPTY       39     /* Directory not empty */
#define ENAMETOOLONG    36     /* File or path name too long */
#define ELOOP           40     /* Too many symbolic links */
#define EOPNOTSUPP      95     /* Operation not supported on socket */
#define EPFNOSUPPORT    96     /* Protocol family not supported */
#define ECONNRESET      104    /* Connection reset by peer */
#define ENOBUFS         105    /* No buffer space available */
#define EAFNOSUPPORT    97    /* Address family not supported by protocol family */
#define EPROTOTYPE      91    /* Protocol wrong type for socket */
#define ENOTSOCK        88    /* Socket operation on non-socket */
#define ENOPROTOOPT     92    /* Protocol not available */
#define ESHUTDOWN       108    /* Can't send after socket shutdown */
#define ECONNREFUSED    111    /* Connection refused */
#define EADDRINUSE      98    /* Address already in use */
#define ECONNABORTED    103    /* Software caused connection abort */
#define ENETUNREACH     101    /* Network is unreachable */
#define ENETDOWN        100    /* Network interface is not configured */
#define ETIMEDOUT       110    /* Connection timed out */
#define EHOSTDOWN       112    /* Host is down */
#define EHOSTUNREACH    113    /* Host is unreachable */
#define EINPROGRESS     115    /* Connection already in progress */
#define EALREADY        114    /* Socket already connected */
#define EDESTADDRREQ    89    /* Destination address required */
#define EMSGSIZE        90    /* Message too long */
#define EPROTONOSUPPORT 93    /* Unknown protocol */
#define ESOCKTNOSUPPORT 94    /* Socket type not supported */
#define EADDRNOTAVAIL   99    /* Address not available */
#define ENETRESET       102    /* Connection aborted by network */
#define EISCONN         106    /* Socket is already connected */
#define ENOTCONN        107    /* Socket is not connected */
#define ETOOMANYREFS    109    /* Too many references: cannot splice */
#define EPROCLIM        4099    /* Too many processes */
#define EUSERS          87    /* Too many users */
#define EDQUOT          122    /* Reserved */
#define ESTALE          116    /* Reserved */
#define ENOTSUP         EOPNOTSUPP    /* Not supported */
#define ENOMEDIUM       123    /* No medium found */
#define EILSEQ          84    /* Illegal byte sequence */
#define EOVERFLOW       75    /* Value too large for defined data type */
#define ECANCELED       125    /* Operation canceled */
#define ENOTRECOVERABLE 131    /* State not recoverable */
#define EOWNERDEAD      130    /* Previous owner died */
#define ESTRPIPE        86    /* Streams pipe error */
#define EHWPOISON       133    /* Memory page has hardware error */
#define EISNAM          120    /* Is a named type file */
#define EKEYEXPIRED     127    /* Key has expired */
#define EKEYREJECTED    129    /* Key was rejected by service */
#define EKEYREVOKED     128    /* Key has been revoked */
#define EWOULDBLOCK     EAGAIN /* Operation would block */

#define __ELASTERROR    2000 /* Users can add values starting here */

#endif /* _SYS_ERRNO_H */
