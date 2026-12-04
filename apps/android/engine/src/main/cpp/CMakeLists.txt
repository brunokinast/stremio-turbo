cmake_minimum_required(VERSION 3.22)
project(engine_jni C)
add_library(engine_jni SHARED engine_jni.c)
target_link_libraries(engine_jni dl log)
