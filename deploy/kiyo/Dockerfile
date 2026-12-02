FROM ghcr.io/treehog2/kukkiri@sha256:641ea90c0914559008977c201bf04c57a69f650d2a1827b38f99bb4961aa2d52
COPY api.py /opt/patool-kiyo/api.py
USER 1000:1000
EXPOSE 9010
ENTRYPOINT ["python3", "/opt/patool-kiyo/api.py"]
CMD []
