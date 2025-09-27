#!/bin/bash
WORK_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
cd $WORK_DIR

task=$1

if [ "$task" == "start" ]; then
    nohup ./tcpproxy >> app.log 2>&1 &
fi

if [ "$task" == "stop" ]; then
    pkill -f tcpproxy
    echo "tcpproxy stopped"
fi
