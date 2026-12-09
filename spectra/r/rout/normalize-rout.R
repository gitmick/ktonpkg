## normalize-rout.R <in> <out>: R's own output comparison, as a normaliser.
##
## make check compares t.Rout with t.Rout.save by R CMD Rdiff, which is tools::Rdiff(useDiff = TRUE):
## both files go through Rdiff's clean() (R startup header, BATCH footer, IGNORE_RDIFF blocks, environment/
## bytecode/pointer addresses, quotes, 'Time ' and 'Loading required package' lines), and then 'diff -bw'
## compares them, ignoring white space. This script writes clean(<in>) with all white space removed, so two
## outputs are equal here exactly when Rdiff would report no difference.
##
## clean() is taken from the running R's tools::Rdiff, not copied: the normaliser is R 4.5.1's own rule.
## The normaliser runs in the r@4.5.1 image itself (Rscript --vanilla), pinned by digest.
args <- commandArgs(TRUE)
if (length(args) != 2L) stop("usage: normalize-rout.R <in> <out>")
clean <- NULL
for (e in as.list(body(tools::Rdiff)))
    if (is.call(e) && identical(e[[1L]], as.name("<-")) && identical(e[[2L]], as.name("clean")))
        clean <- e[[3L]]
if (is.null(clean)) stop("tools::Rdiff has no clean()")
env <- new.env(parent = asNamespace("tools"))
env$forEx <- FALSE          # R CMD Rdiff without -e, as make check calls it
env$nullPointers <- TRUE    # Rdiff's default
clean <- eval(clean, env)
txt <- readLines(args[1L], warn = FALSE)
txt <- clean(txt)
txt <- gsub("[[:space:]]+", "", txt, useBytes = TRUE)   # diff -bw
writeLines(txt, args[2L], useBytes = TRUE)
