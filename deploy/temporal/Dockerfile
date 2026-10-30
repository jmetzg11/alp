# The Temporal CLI's dev server: Temporal and its UI in one binary, with
# everything stored in one SQLite file on the Fly volume.
FROM temporalio/temporal:1.9.1

# The image runs as the temporal user, but Fly mounts volumes owned by root,
# so SQLite couldn't create its file. The app is private, so root is fine.
USER root

EXPOSE 7233 8233
CMD ["server", "start-dev", \
     "--ip", "0.0.0.0", \
     "--ui-ip", "0.0.0.0", \
     "--db-filename", "/data/temporal.db"]
